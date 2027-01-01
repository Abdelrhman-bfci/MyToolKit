package logs

import (
	"regexp"
	"sort"
	"strconv"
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

// CompareCall is one call as a comparison sees it.
type CompareCall struct {
	Code          string           `json:"code,omitempty"`
	Caller        string           `json:"caller,omitempty"`
	Service       string           `json:"service,omitempty"`
	Status        string           `json:"status,omitempty"`
	StatusMessage string           `json:"statusMessage,omitempty"`
	Receiver      string           `json:"receiver,omitempty"`
	ClientURL     string           `json:"clientUrl,omitempty"`
	Complete      bool             `json:"complete"`
	Duration      *int64           `json:"duration,omitempty"`
	Messages      []CompareMessage `json:"messages"`
}

// CompareMessage is one message inside a compared call.
type CompareMessage struct {
	Kind     string `json:"kind,omitempty"`
	Code     string `json:"code,omitempty"`
	Sender   string `json:"sender,omitempty"`
	Receiver string `json:"receiver,omitempty"`
	Body     int    `json:"body,omitempty"`
}

// CompareEvent is one message event with its time measured from the flow start.
type CompareEvent struct {
	Kind          string `json:"kind,omitempty"`
	Direction     string `json:"direction,omitempty"`
	Caller        string `json:"caller,omitempty"`
	Service       string `json:"service,omitempty"`
	Code          string `json:"code,omitempty"`
	Status        string `json:"status,omitempty"`
	StatusMessage string `json:"statusMessage,omitempty"`
	Sender        string `json:"sender,omitempty"`
	Receiver      string `json:"receiver,omitempty"`
	ClientURL     string `json:"clientUrl,omitempty"`
	Format        string `json:"format,omitempty"`
	Offset        *int64 `json:"offset,omitempty"`
	Body          int    `json:"body,omitempty"`
}

// CompareSetting is one logged setting or decision.
type CompareSetting struct {
	Kind      string `json:"kind,omitempty"`
	Component string `json:"component,omitempty"`
	Category  string `json:"category,omitempty"`
	Name      string `json:"name,omitempty"`
	Value     string `json:"value,omitempty"`
	Inferred  bool   `json:"inferred"`
}

// CompareIssue is one issue in either flow.
type CompareIssue struct {
	Kind          string   `json:"kind,omitempty"`
	Service       string   `json:"service,omitempty"`
	Code          string   `json:"code,omitempty"`
	Status        string   `json:"status,omitempty"`
	StatusMessage string   `json:"statusMessage,omitempty"`
	Site          string   `json:"site,omitempty"`
	HTTP          string   `json:"http,omitempty"`
	Causes        []string `json:"causes,omitempty"`
}

// CompareRow is one aligned pair. A is the left flow, B the right one.
type CompareRow[T any] struct {
	A      *T     `json:"a,omitempty"`
	B      *T     `json:"b,omitempty"`
	I      int    `json:"i"`
	J      int    `json:"j"`
	Change string `json:"change"`
}

// Comparison is the values-and-logic view of two flows.
type Comparison struct {
	Calls    []CompareRow[CompareCall]    `json:"calls"`
	Events   []CompareRow[CompareEvent]   `json:"events"`
	Settings []CompareRow[CompareSetting] `json:"settings"`
	Issues   []CompareRow[CompareIssue]   `json:"issues"`
}

// Changes reports how many rows differ in any part of the comparison.
func (c *Comparison) Changes() int {
	n := 0
	for _, list := range [][]string{changesOf(c.Calls), changesOf(c.Events), changesOf(c.Settings), changesOf(c.Issues)} {
		for _, change := range list {
			if change != "Same" {
				n++
			}
		}
	}
	return n
}

func changesOf[T any](rows []CompareRow[T]) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.Change
	}
	return out
}

// align matches repeated operations in occurrence order, not by invocation
// identifiers, and keeps the original step number on each side.
func align[T any](left, right []T, key func(T) string, values func(T) string, ordered bool) []CompareRow[T] {
	type bucket struct {
		rows []int
		next int
	}
	groups := map[string]*bucket{}
	rows := make([]CompareRow[T], 0, len(left)+len(right))
	for i := range left {
		id := key(left[i])
		group, ok := groups[id]
		if !ok {
			group = &bucket{}
			groups[id] = group
		}
		item := left[i]
		rows = append(rows, CompareRow[T]{A: &item, I: i})
		group.rows = append(group.rows, len(rows)-1)
	}
	for j := range right {
		id := key(right[j])
		item := right[j]
		placed := false
		if group, ok := groups[id]; ok && group.next < len(group.rows) {
			row := &rows[group.rows[group.next]]
			group.next++
			row.B = &item
			row.J = j
			placed = true
		}
		if !placed {
			rows = append(rows, CompareRow[T]{B: &item, J: j})
		}
	}
	for i := range rows {
		row := &rows[i]
		switch {
		case row.A == nil:
			row.Change = "Only B"
		case row.B == nil:
			row.Change = "Only A"
		case values(*row.A) != values(*row.B):
			row.Change = "Changed"
		case ordered && row.I != row.J:
			row.Change = "Moved"
		default:
			row.Change = "Same"
		}
	}
	return rows
}

func operation(code string) string { return codeCleanRx.ReplaceAllString(code, "") }

func compareItems(f *Flow, valuesOnly bool) ([]CompareCall, []CompareEvent, []CompareSetting, []CompareIssue) {
	body := func(e *Event) int {
		if e.Payload == nil {
			return 0
		}
		if valuesOnly {
			return e.Payload.ValueID
		}
		return e.Payload.ID
	}
	var calls []CompareCall
	for _, call := range f.Integrations {
		if len(call.Messages) == 0 {
			continue
		}
		item := CompareCall{Code: call.Messages[0].Code, Caller: call.Caller, Service: call.Service,
			Status: call.Status, StatusMessage: call.StatusMessage, Receiver: call.Receiver,
			ClientURL: call.ClientURL, Complete: call.Complete}
		if !valuesOnly {
			item.Duration = call.Duration
		}
		for _, m := range call.Messages {
			item.Messages = append(item.Messages, CompareMessage{Kind: m.Kind, Code: m.Code, Sender: m.Sender, Receiver: m.Receiver, Body: body(m)})
		}
		calls = append(calls, item)
	}
	var events []CompareEvent
	var settings []CompareSetting
	for _, e := range f.Events {
		switch e.Kind {
		case "request", "response", "payload":
			item := CompareEvent{Kind: e.Kind, Direction: e.Direction, Caller: e.Caller, Service: e.Service,
				Code: e.Code, Status: e.Status, StatusMessage: e.StatusMessage, Sender: e.Sender,
				Receiver: e.Receiver, ClientURL: e.ClientURL, Body: body(e)}
			if e.Payload != nil {
				item.Format = e.Payload.Format
			}
			if !valuesOnly && e.Time != nil && f.Start != nil {
				offset := *e.Time - *f.Start
				item.Offset = &offset
			}
			events = append(events, item)
		case "config", "decision":
			settings = append(settings, CompareSetting{Kind: e.Kind, Component: e.Component, Category: e.Category, Name: e.Name, Value: e.Value, Inferred: e.Inferred})
		}
	}
	var issues []CompareIssue
	for _, e := range f.Issues {
		issues = append(issues, CompareIssue{Kind: e.Kind, Service: e.Service, Code: e.Code, Status: e.Status,
			StatusMessage: e.StatusMessage, Site: e.Site, HTTP: e.HTTP, Causes: e.Causes})
	}
	return calls, events, settings, issues
}

// CompareFlows aligns two flows and marks what changed. Measured timings are
// left out when valuesOnly is set, so a rerun that was merely slower is not a
// difference.
func CompareFlows(a, b *Flow, valuesOnly bool) *Comparison {
	xa, ea, sa, ia := compareItems(a, valuesOnly)
	xb, eb, sb, ib := compareItems(b, valuesOnly)
	return &Comparison{
		Calls: align(xa, xb,
			func(c CompareCall) string { return c.Caller + "\x00" + c.Service + "\x00" + operation(c.Code) },
			func(c CompareCall) string { return callValues(c) }, true),
		Events: align(ea, eb,
			func(e CompareEvent) string {
				direction := e.Direction
				if direction == "" {
					direction = e.Kind
				}
				return direction + "\x00" + e.Caller + "\x00" + e.Service + "\x00" + e.Code
			},
			func(e CompareEvent) string { return eventValues(e) }, true),
		Settings: align(sa, sb,
			func(s CompareSetting) string {
				return s.Kind + "\x00" + s.Component + "\x00" + s.Category + "\x00" + s.Name
			},
			func(s CompareSetting) string { return s.Value + "\x00" + boolText(s.Inferred) }, false),
		Issues: align(ia, ib,
			func(i CompareIssue) string { return i.Kind + "\x00" + i.Service + "\x00" + i.Code },
			func(i CompareIssue) string {
				return i.Status + "\x00" + i.StatusMessage + "\x00" + i.Site + "\x00" + i.HTTP + "\x00" + strings.Join(i.Causes, "\x00")
			}, false),
	}
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func callValues(c CompareCall) string {
	var b strings.Builder
	b.WriteString(c.Status + "\x00" + c.StatusMessage + "\x00")
	if c.Duration != nil {
		b.WriteString(strconv.FormatInt(*c.Duration, 10))
	}
	b.WriteString("\x00" + c.Receiver + "\x00" + c.ClientURL + "\x00" + boolText(c.Complete))
	for _, m := range c.Messages {
		b.WriteString("\x00" + m.Kind + "\x00" + m.Code + "\x00" + m.Sender + "\x00" + m.Receiver + "\x00" + strconv.Itoa(m.Body))
	}
	return b.String()
}

func eventValues(e CompareEvent) string {
	var b strings.Builder
	b.WriteString(e.Status + "\x00" + e.StatusMessage + "\x00")
	if e.Offset != nil {
		b.WriteString(strconv.FormatInt(*e.Offset, 10))
	}
	b.WriteString("\x00" + e.Sender + "\x00" + e.Receiver + "\x00" + e.ClientURL + "\x00" + e.Format + "\x00" + strconv.Itoa(e.Body))
	return b.String()
}

// FlowSummary describes one flow for a question: codes, states, timings,
// issue types and setting names, never identifiers, values or file names.
func FlowSummary(f *Flow) string { return describeFlow(f, "") }

// CompareContext is the summary a question about two flows carries: codes,
// states, timings and setting names, never file names, identifiers or values.
func CompareContext(a, b *Flow) string {
	parts := []string{describeFlow(a, "A")}
	if b != nil {
		parts = append(parts, describeFlow(b, "B"))
		var changed []string
		for _, row := range CompareFlows(a, b, false).Settings {
			if row.Change == "Same" {
				continue
			}
			name := ""
			if row.A != nil {
				name = row.A.Name
			} else if row.B != nil {
				name = row.B.Name
			}
			changed = append(changed, contextLabel(name)+" ("+row.Change+")")
			if len(changed) == 12 {
				break
			}
		}
		if len(changed) > 0 {
			parts = append(parts, "Configuration differences · "+strings.Join(changed, ", "))
		}
	}
	text := strings.Join(parts, "\n\n")
	if len(text) > 12000 {
		text = text[:12000]
	}
	return text
}

var (
	contextPlainRx = regexp.MustCompile(`^[\w.$() -]{1,100}$`)
	contextIDRx    = regexp.MustCompile(`(?i)(?:[a-f\d]{16}|[a-f\d]{8}-[a-f\d]{4}-|\d{7,})`)
	contextCodeRx  = regexp.MustCompile(`^-?\d{1,6}$`)
	contextSiteRx  = regexp.MustCompile(`^[\w$]+\.java:\d{1,6}$`)
)

func contextLabel(v string) string {
	if contextPlainRx.MatchString(v) && !contextIDRx.MatchString(v) {
		return v
	}
	return "unknown"
}

func contextStatus(v string) string {
	if contextCodeRx.MatchString(v) {
		return v
	}
	return "unknown"
}

func contextMillis(v *int64) string {
	if v == nil {
		return "unknown"
	}
	return strconv.FormatInt(*v, 10) + " ms"
}

func describeFlow(f *Flow, side string) string {
	lines := []string{"Flow " + side + " · " + contextLabel(f.Code) + " · " + f.State +
		" · status " + contextStatus(f.Status) + " · observed " + contextMillis(f.Duration),
		strconv.Itoa(len(f.Integrations)) + " calls, " + strconv.Itoa(len(f.Issues)) + " issues"}
	for i, issue := range f.Issues {
		if i == 6 {
			break
		}
		line := "Issue · " + contextLabel(issue.Code) + " · " + contextLabel(issue.Service) + " · status " + contextStatus(firstNonEmpty(issue.Status, issue.HTTP))
		if contextSiteRx.MatchString(issue.Site) {
			line += " · " + issue.Site
		}
		lines = append(lines, line)
	}
	for i, call := range f.Integrations {
		if i == 24 {
			break
		}
		code := ""
		if len(call.Messages) > 0 {
			code = call.Messages[0].Code
		}
		line := strconv.Itoa(i+1) + ". " + contextLabel(code) + " · " + contextLabel(call.Caller) + " → " +
			contextLabel(call.Service) + " · " + contextMillis(call.Duration) + " · status " + contextStatus(call.Status)
		if !call.Complete {
			line += " · partial"
		}
		lines = append(lines, line)
	}
	var settings []string
	for _, e := range f.Events {
		if e.Kind != "config" || len(settings) == 14 {
			continue
		}
		settings = append(settings, contextLabel(e.Name))
	}
	if len(settings) > 0 {
		lines = append(lines, "Logged settings · "+strings.Join(settings, ", "))
	}
	text := strings.Join(lines, "\n")
	if len(text) > 5100 {
		text = text[:5070] + "\n[partial summary]"
	}
	return text
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
