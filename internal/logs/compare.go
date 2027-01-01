package logs

import (
	"regexp"
	"sort"
	"strings"
)

// Only known execution metadata is ignored when two things are compared: the
// header stamp, correlation identifiers, worker names and measured timings.
// Everything else, including an amount or a timeout setting, is a value.
const metaField = `(?:request[._ -]?u?id|(?:async|exception)[._ -]?(?:rq)?u?id|rqUID|traceparent|trace[._ -]?id|(?:parent[._ -]?)?span[._ -]?id|thread(?:[._ -]?(?:name|id))?|task[._ -]?id|@?timestamp|timeUnixNano)`

var (
	metaStampRx    = regexp.MustCompile(`^\s*(?:\[\d{1,2}/\d{1,2}/\d{2,4} \d\d?:\d\d:\d\d[.:]\d+ [^\]]+\]|\d\d?-[A-Za-z]{3}-\d{4} \d\d:\d\d:\d\d\.\d+|\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?)`)
	metaPairsRx    = regexp.MustCompile(`(?i)(\b` + metaField + `["']?\s*[:=]\s*)("[^"\n]*"|'[^'\n]*'|[\w.+:-]+)`)
	metaTagsRx     = regexp.MustCompile(`(?i)(<(?:[\w.-]+:)?` + metaField + `>\s*)([^<\r\n]+)`)
	metaTimingRx   = regexp.MustCompile(`(?i)(\b(?:elapsed(?:Time)?|duration|execution time|response time|time taken|took)\s*[:=]?\s*)(\d+(?:\.\d+)?\s*(?:ms|milliseconds?|seconds?|s)\b)`)
	metaJSONTime   = regexp.MustCompile(`(?i)^\s*\{.*"(?:level|severityText|logger|trace[_-]?id)"\s*:`)
	metaLogfmt     = regexp.MustCompile(`(?i)^(?:time|ts|level)=`)
	metaTimeRx     = regexp.MustCompile(`(?i)(\b(?:time|ts)["']?\s*[:=]\s*)("[^"\n]*"|[\w.+:-]+)`)
	metaTaskRx     = regexp.MustCompile(`(?i)^\s+\(?(?:default\s+)?task[- ]\d+\)?(?:\s+|$)`)
	metaMCCRx      = regexp.MustCompile(`^\s+\w+\s+\[([^\]]+)\]\s+([\w-]+)`)
	metaWorkerRx   = regexp.MustCompile(`^\s+(\S.{0,120}?)\s{2,}`)
	metaBracketRx  = regexp.MustCompile(`^\s+(?:[A-Z]+\s+)?\[([^\]]+)\]`)
	metaStampMCCRx = regexp.MustCompile(`^\s*\d\d?-`)
	metaLeadRx     = regexp.MustCompile(`^\s*(?:[A-Z]+\s+)?\[?$`)
)

type span struct{ from, to int }

// metadataKey is the text with execution metadata replaced by a marker, so two
// records can be aligned even though their ids and timings differ.
func metadataKey(text, thread string) (string, []string) {
	if strings.Contains(text, "\x00") {
		return text, nil
	}
	var ranges []span
	if loc := metaStampRx.FindStringIndex(text); loc != nil {
		header := text[loc[0]:loc[1]]
		ranges = append(ranges, span{0, loc[1]})
		rest := text[loc[1]:]
		if m := metaTaskRx.FindString(rest); m != "" {
			ranges[0].to += len(m)
		} else if m := metaMCCRx.FindStringSubmatchIndex(rest); m != nil && metaStampMCCRx.MatchString(header) {
			from := loc[1] + m[2] - 1
			ranges = append(ranges, span{from, from + m[3] - m[2]})
			to := loc[1] + m[1]
			ranges = append(ranges, span{to - (m[5] - m[4]), to})
		} else {
			worker := thread
			if worker == "" {
				if m := metaBracketRx.FindStringSubmatch(rest); m != nil {
					worker = m[1]
				} else if m := metaWorkerRx.FindStringSubmatch(rest); m != nil {
					worker = m[1]
				}
			}
			if at := strings.Index(rest, worker); worker != "" && at >= 0 && at < 25 && metaLeadRx.MatchString(rest[:at]) {
				end := at + len(worker)
				if end >= len(rest) || rest[end] == ' ' || rest[end] == ']' {
					ranges = append(ranges, span{loc[1] + at, loc[1] + end})
				}
			}
		}
	}
	patterns := []*regexp.Regexp{metaPairsRx, metaTagsRx, metaTimingRx}
	if metaJSONTime.MatchString(text) || metaLogfmt.MatchString(text) {
		patterns = append(patterns, metaTimeRx)
	}
	for _, rx := range patterns {
		for _, m := range rx.FindAllStringSubmatchIndex(text, -1) {
			ranges = append(ranges, span{m[2], m[1]})
		}
	}
	if len(ranges) == 0 {
		return text, nil
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].from < ranges[j].from })
	var key strings.Builder
	var ignored []string
	start := 0
	for _, r := range ranges {
		if r.from < start {
			continue
		}
		key.WriteString(text[start:r.from])
		key.WriteString("\x00")
		ignored = append(ignored, text[r.from:r.to])
		start = r.to
	}
	key.WriteString(text[start:])
	return key.String(), ignored
}

// payloadKey is the identity of a payload's values, used to notice a changed
// body without keeping a second copy of it.
func payloadKey(raw string) string {
	key, _ := metadataKey(raw, "")
	return key
}
