package logs

import (
	"sort"
	"strings"
)

// sourceLog is one file's parsed index: the physical records and the byte
// offsets needed to read a request back out of the original file.
type sourceLog struct {
	Source  string
	Records []RecordInfo
	Count   int
	Offsets []int
	Text    string
}

// Session is everything the window shows for one selection of files.
type Session struct {
	Flows  []*Flow  `json:"flows"`
	Traces []*Flow  `json:"traces"`
	Spans  []*Flow  `json:"spans"`
	Stats  Stats    `json:"stats"`
	Files  []string `json:"files"`

	Bodies map[int]string
	Logs   map[string]*sourceLog
}

// splitLines keeps the byte offset of every physical line and accepts mixed
// line endings, as a file written on Windows and read on a server can have.
func splitLines(text string) ([]string, []int) {
	var lines []string
	var offsets []int
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] != '\n' && text[i] != '\r' {
			continue
		}
		offsets = append(offsets, start)
		lines = append(lines, text[start:i])
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			i++
		}
		start = i + 1
	}
	if start < len(text) {
		offsets = append(offsets, start)
		lines = append(lines, text[start:])
	}
	return lines, offsets
}

// indexLog reads one file and keeps its record index beside the events.
func indexLog(source, text string, emit func(*Event), stats *Stats) *sourceLog {
	lines, offsets := splitLines(text)
	log := &sourceLog{Source: source, Offsets: offsets, Text: text, Count: len(lines)}
	p := NewParser(emit, stats)
	p.OnRecord = func(info RecordInfo) { log.Records = append(log.Records, info) }
	for i, line := range lines {
		p.Consume(strings.TrimSuffix(line, "\r"), i+1)
	}
	p.Finish()
	return log
}

func recordIndex(records []RecordInfo, line int) int {
	return sort.Search(len(records), func(i int) bool { return records[i].Line > line }) - 1
}

// assignLogRanges anchors each flow to the physical lines it was read from.
func assignLogRanges(flows []*Flow, logs map[string]*sourceLog) {
	type claim struct {
		flow   *Flow
		source string
		scope  *scopeRanges
	}
	var claims []claim
	for _, flow := range flows {
		files := map[string]*scopeRanges{}
		var order []string
		for _, event := range flow.Events {
			for _, ref := range event.Refs {
				log := logs[ref.Source]
				if log == nil {
					continue
				}
				scope, ok := files[ref.Source]
				if !ok {
					scope = &scopeRanges{last: -1, traceID: flow.TraceID}
					files[ref.Source] = scope
					order = append(order, ref.Source)
				}
				for _, line := range []int{ref.Line, ref.RouteLine, ref.PayloadLine, ref.URLLine} {
					if line <= 0 {
						continue
					}
					index := recordIndex(log.Records, line)
					if index < 0 || index >= len(log.Records) || log.Records[index].Thread != flow.Thread {
						continue
					}
					if index > scope.last {
						scope.last = index
					}
					log.Records[index].scope = scope
				}
				if scope.last < 0 {
					continue
				}
				if event.Caller == "Client" || event.Caller == "MCC" {
					if event.Kind == "request" {
						scope.open = true
					}
					if event.Kind == "response" {
						scope.open = false
					}
				}
			}
		}
		for _, source := range order {
			claims = append(claims, claim{flow: flow, source: source, scope: files[source]})
		}
	}
	// Include ordinary diagnostics and every continuation of each record. If
	// the inbound response is missing, the next invocation on that worker
	// closes the trace, so a long timeout keeps its final stack trace.
	for _, log := range logs {
		active := map[string]*scopeRanges{}
		byTrace := map[string]map[string]*scopeRanges{}
		for i, rec := range log.Records {
			var scope *scopeRanges
			tagged := (*scopeRanges)(nil)
			if rec.Trace.TraceID != "" {
				if m, ok := byTrace[rec.Thread]; ok {
					tagged = m[rec.Trace.TraceID]
				}
			}
			switch {
			case rec.scope != nil:
				scope = rec.scope
			case tagged != nil:
				scope = tagged
			case rec.Trace.TraceID != "" && active[rec.Thread] != nil && active[rec.Thread].traceID != "" && active[rec.Thread].traceID != rec.Trace.TraceID:
				scope = nil
			default:
				scope = active[rec.Thread]
			}
			if scope == nil {
				continue
			}
			last := log.Count
			if i+1 < len(log.Records) {
				last = log.Records[i+1].Line - 1
			}
			if n := len(scope.ranges); n > 0 && scope.ranges[n-1].Last == rec.Line-1 {
				scope.ranges[n-1].Last = last
			} else {
				scope.ranges = append(scope.ranges, Line{Line: rec.Line, Last: last})
			}
			if rec.Thread == "" {
				continue
			}
			pending := i < scope.last || scope.open
			if pending {
				active[rec.Thread] = scope
			} else {
				delete(active, rec.Thread)
			}
			if scope.traceID != "" {
				if byTrace[rec.Thread] == nil {
					byTrace[rec.Thread] = map[string]*scopeRanges{}
				}
				if pending {
					byTrace[rec.Thread][scope.traceID] = scope
				} else {
					delete(byTrace[rec.Thread], scope.traceID)
				}
			}
		}
	}
	// The ranges are complete only after the second pass, so the flows are
	// given their copy here.
	for _, c := range claims {
		if len(c.scope.ranges) == 0 {
			continue
		}
		c.flow.LogRanges = append(c.flow.LogRanges, Range{Source: c.source, Ranges: append([]Line(nil), c.scope.ranges...)})
	}
}

type scopeRanges struct {
	ranges  []Line
	last    int
	open    bool
	traceID string
}

// traceViews builds the trace and span groupings over the same records.
func traceViews(flows []*Flow, logs map[string]*sourceLog) ([]*Flow, []*Flow) {
	traces := map[string]*Flow{}
	spans := map[string]*Flow{}
	var traceOrder, spanOrder []string
	group := func(traceID, spanID string) []*Flow {
		if traceID == "" {
			return nil
		}
		if traces[traceID] == nil {
			traces[traceID] = &Flow{ID: traceID, Scope: "trace", TraceID: traceID}
			traceOrder = append(traceOrder, traceID)
		}
		out := []*Flow{traces[traceID]}
		if spanID != "" {
			key := traceID + ":" + spanID
			if spans[key] == nil {
				spans[key] = &Flow{ID: spanID, Scope: "span", TraceID: traceID}
				spanOrder = append(spanOrder, key)
			}
			out = append(out, spans[key])
		}
		return out
	}
	recordGroup := map[string][]traceRecord{}
	for _, log := range logs {
		for i, rec := range log.Records {
			if rec.Trace.TraceID == "" {
				continue
			}
			last := log.Count + 1
			if i+1 < len(log.Records) {
				last = log.Records[i+1].Line
			}
			row := traceRecord{Line: rec.Line, Thread: rec.Thread, Time: rec.Time, Component: rec.Component, Level: rec.Level, Source: log.Source}
			for _, f := range group(rec.Trace.TraceID, rec.Trace.SpanID) {
				key := f.Scope + "\x00" + f.ID + "\x00" + f.TraceID
				recordGroup[key] = append(recordGroup[key], row)
				n := len(f.LogRanges)
				if n == 0 || f.LogRanges[n-1].Source != log.Source {
					f.LogRanges = append(f.LogRanges, Range{Source: log.Source})
					n++
				}
				ranges := f.LogRanges[n-1].Ranges
				if len(ranges) > 0 && ranges[len(ranges)-1].Last == rec.Line-1 {
					ranges[len(ranges)-1].Last = last - 1
				} else {
					ranges = append(ranges, Line{Line: rec.Line, Last: last - 1})
				}
				f.LogRanges[n-1].Ranges = ranges
			}
		}
	}
	for _, flow := range flows {
		for _, e := range flow.Events {
			if e.TraceID == "" {
				continue
			}
			for _, f := range group(e.TraceID, e.SpanID) {
				copied := *e
				f.Events = append(f.Events, &copied)
			}
		}
	}
	finish := func(order []string, set map[string]*Flow) []*Flow {
		var out []*Flow
		for _, key := range order {
			f := set[key]
			if f == nil || len(f.Events) == 0 && len(f.LogRanges) == 0 {
				continue
			}
			out = append(out, summarizeTrace(f))
		}
		sort.SliceStable(out, func(i, j int) bool { return flowStart(out[i]) > flowStart(out[j]) })
		return out
	}
	return finish(traceOrder, traces), finish(spanOrder, spans)
}

type traceRecord struct {
	Line      int    `json:"line"`
	Thread    string `json:"thread,omitempty"`
	Time      *int64 `json:"time,omitempty"`
	Component string `json:"component,omitempty"`
	Level     string `json:"level,omitempty"`
	Source    string `json:"source"`
}

// summarizeTrace is the trace or span view of the same events.
func summarizeTrace(group *Flow) *Flow {
	sort.SliceStable(group.Events, func(i, j int) bool { return eventTime(group.Events[i]) < eventTime(group.Events[j]) })
	summary := summarize(group.ID, group.Events, true)
	summary.Scope = group.Scope
	summary.TraceID = group.TraceID
	summary.LogRanges = group.LogRanges
	if len(summary.Integrations) == 0 {
		summary.Code = "Trace"
	}
	threads := map[string]bool{}
	for _, r := range group.LogRanges {
		_ = r
	}
	for _, e := range group.Events {
		if e.Thread != "" {
			threads[e.Thread] = true
		}
	}
	if len(threads) == 1 {
		for t := range threads {
			summary.Thread = t
		}
	} else if len(threads) > 1 {
		for t := range threads {
			summary.Threads = append(summary.Threads, t)
		}
		sort.Strings(summary.Threads)
	}
	return summary
}

// Analyze reads the selected files and returns the flows, traces and spans.
func Analyze(sources []string, texts []string) *Session {
	sources = uniqueSources(sources)
	session := &Session{Files: sources, Logs: map[string]*sourceLog{}}
	var events []*Event
	for i, text := range texts {
		source := sources[i]
		log := indexLog(source, text, func(e *Event) {
			e.Source = source
			events = append(events, e)
		}, &session.Stats)
		session.Logs[source] = log
	}
	session.Flows = GroupEvents(events)
	assignLogRanges(session.Flows, session.Logs)
	session.Bodies = indexBodies(session.Flows)
	session.Traces, session.Spans = traceViews(session.Flows, session.Logs)
	// An empty list is an empty list, never null: the window reads these as
	// arrays and a missing one would stop the page.
	if session.Flows == nil {
		session.Flows = []*Flow{}
	}
	if session.Traces == nil {
		session.Traces = []*Flow{}
	}
	if session.Spans == nil {
		session.Spans = []*Flow{}
	}
	for _, list := range [][]*Flow{session.Flows, session.Traces, session.Spans} {
		for _, flow := range list {
			if flow.Events == nil {
				flow.Events = []*Event{}
			}
			if flow.Issues == nil {
				flow.Issues = []*Event{}
			}
			if flow.Integrations == nil {
				flow.Integrations = []*Call{}
			}
		}
	}
	return session
}

// ReadLines returns the original text of the given line ranges.
func (s *Session) ReadLines(source string, ranges []Line) string {
	log := s.Logs[source]
	if log == nil {
		return ""
	}
	lines, _ := splitLines(log.Text)
	var b strings.Builder
	for _, r := range ranges {
		for n := r.Line; n <= r.Last && n >= 1 && n <= len(lines); n++ {
			b.WriteString(lines[n-1])
			b.WriteString("\n")
		}
	}
	return b.String()
}

// Payload returns a body by the id a flow carries.
func (s *Session) Payload(id int) (string, bool) {
	raw, ok := s.Bodies[id]
	return raw, ok
}

// SourceLineNumbers lists the physical lines of a set of ranges.
func SourceLineNumbers(ranges []Line) []int {
	var numbers []int
	for _, r := range ranges {
		for n := r.Line; n <= r.Last; n++ {
			numbers = append(numbers, n)
		}
	}
	return numbers
}
