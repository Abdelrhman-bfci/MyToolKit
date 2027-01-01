package logs

import (
	"regexp"
	"strings"
)

// TraceStep is one class's turn in a request: the logger that spoke, what came
// in, what went out, the settings it read and the issues it raised. Logger
// names are evidence of order, not a Java call stack, so a class that appears
// twice gets two steps.
type TraceStep struct {
	Name     string       `json:"name"`
	Activity string       `json:"activity,omitempty"`
	Thread   string       `json:"thread,omitempty"`
	SpanID   string       `json:"spanId,omitempty"`
	Time     *int64       `json:"time,omitempty"`
	Line     int          `json:"line"`
	Methods  []string     `json:"methods,omitempty"`
	Records  int          `json:"records"`
	Input    []TraceValue `json:"input"`
	Output   []TraceValue `json:"output"`
	Config   []TraceValue `json:"config"`
	Issues   []*Event     `json:"issues"`
}

// TraceValue is one value a step carried, with the line it was read from.
type TraceValue struct {
	Line   int    `json:"line"`
	Label  string `json:"label,omitempty"`
	Name   string `json:"name,omitempty"`
	Raw    string `json:"raw"`
	Format string `json:"format,omitempty"`
}

var (
	originLoggerRx = regexp.MustCompile(`^\[?([\w.$]+)\]?\s+(?:FINE(?:R|ST)?|CONFIG|INFO|WARNING|WARN|DEBUG|TRACE|ERROR|FATAL|SEVERE|[1-9IEWAF])\b\s*:?\s*`)
	originHeadRx   = regexp.MustCompile(`^(?:\[)?((?:[\w$]+\.)*[A-Z_$][\w$]*)(?:[.#]([a-z_$][\w$]*)(?:\(\))?)?\]?`)
	memberRx       = regexp.MustCompile(`^([a-z_$][\w$]*)(?:\(\))?`)
	reservedRx     = regexp.MustCompile(`^(?:input|output|config|configuration|request|response|result|return)\b`)
	dispatchRx     = regexp.MustCompile(`(?i)\bExecuting (Task|Decision)\s+([\w.$]+)`)
	createdRx      = regexp.MustCompile(`(?i)\b(Process)\s+([\w.$]+)\s+has been created`)
	routeMarkerRx  = regexp.MustCompile(`(?i)^(?:[-\s]*)(?:(?:gateway|message|request|response)\s+)(received|recieved|sent)\b`)
	urlMarkerRx    = regexp.MustCompile(`(?i)\bURL\s*[:=]`)
	fieldMarkerRx  = regexp.MustCompile(`(?i)^(?:-+\s*)?(?:<--\s*)?((?:[\w$]*?)(input|output)(?:Data|Params|Parameters)?\b(?:\s+[\w ]{1,45})?|(?:[\w.]+\s+)?(request|response|result|return)(?:\s+(?:body|data|payload))?)\s*(?:-->|[:=])\s*`)
	outputTextRx   = regexp.MustCompile(`(?i)^(?:the\s+)?[\w ]{0,50}\boutput\s+(?:status|value|data)\b`)
	returnTextRx   = regexp.MustCompile(`^return\s+.+[:=]`)
	configTextRx   = regexp.MustCompile(`(?i)\bconfig(?:uration)?\b\s*(?:[:=]|\[|[\w .-]{1,65}[:=])|\bpre-resolved timeouts\b`)
	secretTextRx   = regexp.MustCompile(`(?i)password|secret|token|credential|api.?key`)
	leadingNoiseRx = regexp.MustCompile(`^\s*[-:]?\s*`)
	markerSepRx    = regexp.MustCompile(`[:<]`)
)

// traceOrigin reads the class, the method and the activity a log line names.
func traceOrigin(message string) (name, method, text, activity string) {
	if m := originLoggerRx.FindStringSubmatch(message); m != nil {
		name = m[1]
		text = message[len(m[0]):]
	} else {
		text = message
	}
	if m := originHeadRx.FindStringSubmatch(text); m != nil && followedByBreak(text[len(m[0]):]) {
		head := m[1]
		short := name
		if i := strings.LastIndex(short, "."); i >= 0 {
			short = short[i+1:]
		}
		if head == name || head == short || strings.Contains(head, ".") || m[2] != "" {
			if name == "" || strings.Contains(head, ".") {
				name = head
			}
			text = strings.TrimLeft(text[len(m[0]):], " \t")
			if m[2] == "" && !reservedRx.MatchString(text) {
				if member := memberRx.FindStringSubmatch(text); member != nil && followedByBreak(text[len(member[0]):]) {
					method = member[1]
					text = text[len(member[0]):]
				}
			} else if m[2] != "" {
				method = m[2]
			}
		}
	}
	text = leadingNoiseRx.ReplaceAllString(text, "")
	if m := dispatchRx.FindStringSubmatch(text); m != nil {
		activity = m[2]
	} else if m := createdRx.FindStringSubmatch(text); m != nil {
		activity = m[2]
	}
	return name, method, text, activity
}

// followedByBreak reports whether the match ended at a word boundary.
func followedByBreak(rest string) bool {
	if rest == "" {
		return true
	}
	switch rest[0] {
	case ' ', '\t', ':', '<':
		return true
	}
	return false
}

// messageSide says which way a message went, relative to the class that logged it.
func messageSide(e *Event) string {
	request := e.Direction == "request" || (e.Direction == "" && e.Kind == "request")
	if request == (e.Caller == "Gateway") {
		return "output"
	}
	return "input"
}

// traceMarker reads a value a log line names without a message around it.
func traceMarker(text string) (side, label, value string, ok bool) {
	if m := routeMarkerRx.FindStringSubmatch(text); m != nil {
		if urlMarkerRx.MatchString(text) {
			return "", "", "", false
		}
		side = "input"
		if strings.EqualFold(m[1], "sent") {
			side = "output"
		}
		label = strings.TrimSpace(markerSepRx.Split(text, 2)[0])
		if i := strings.Index(text, ":"); i >= 0 {
			value = strings.TrimSpace(text[i+1:])
		}
		return side, label, value, true
	}
	if m := fieldMarkerRx.FindStringSubmatch(text); m != nil {
		side = "output"
		if strings.EqualFold(m[2], "input") || strings.EqualFold(m[3], "request") {
			side = "input"
		}
		return side, strings.TrimSpace(m[1]), text[len(m[0]):], true
	}
	if outputTextRx.MatchString(text) || returnTextRx.MatchString(text) {
		return "output", "Output", text, true
	}
	if configTextRx.MatchString(text) && !secretTextRx.MatchString(text) {
		return "config", "Configuration", text, true
	}
	return "", "", "", false
}

// addTraceEvidence fills a step from the lines of one record.
func addTraceEvidence(step *TraceStep, rec *traceRecordLines, events map[int][]*Event) {
	for i := 0; i < len(rec.lines); i++ {
		item := rec.lines[i]
		trimmed := strings.TrimSpace(item.text)
		evidence := events[item.line]
		var message *Event
		var settings []*Event
		for _, e := range evidence {
			switch e.Kind {
			case "request", "response", "payload":
				if message == nil {
					message = e
				}
			case "config":
				settings = append(settings, e)
			}
		}
		for _, setting := range settings {
			if setting.Endpoint != "" {
				step.Config = append(step.Config, TraceValue{Line: item.line, Name: "Endpoint", Raw: setting.Endpoint})
			}
		}
		hasCategory := false
		for _, setting := range settings {
			label := setting.Category
			if label == "" {
				label = "Configuration"
			} else {
				hasCategory = true
			}
			step.Config = append(step.Config, TraceValue{Line: item.line, Label: label, Name: setting.Name, Raw: setting.Value})
		}
		if hasCategory {
			continue
		}
		if trimmed == "" || commentRx.MatchString(trimmed) {
			continue
		}
		side, label, markerValue, _ := traceMarker(trimmed)
		if message != nil {
			side = messageSide(message)
		}
		start, _ := payloadStart(trimmed)
		bodyText := ""
		if start >= 0 {
			bodyText = trimmed[start:]
		}
		if side == "" && bodyText != "" {
			// An unpaired envelope can still say which way it went.
			if m := envelopeKindRx.FindStringSubmatch(bodyText); m != nil {
				if strings.EqualFold(m[1], "request") {
					side = "input"
				} else {
					side = "output"
				}
			}
		}
		if side == "" {
			continue
		}
		value := bodyText
		if value == "" {
			value = markerValue
		}
		if value == "" && message != nil {
			value = trimmed
		}
		if value == "" {
			if i+1 >= len(rec.lines) {
				continue
			}
			next := rec.lines[i+1]
			if len(events[next.line]) > 0 {
				continue
			}
			if _, _, _, ok := traceMarker(strings.TrimSpace(next.text)); ok {
				continue
			}
			if commentRx.MatchString(strings.TrimSpace(next.text)) {
				continue
			}
			value = strings.TrimSpace(next.text)
			i++
		}
		// Use the same document boundaries as the event list, so two values
		// after one class header stay separate.
		var document *body
		format := "Text"
		if strings.HasPrefix(value, "<") || strings.HasPrefix(value, "{") || strings.HasPrefix(value, "[") {
			captureBody(&document, value, item.line)
			for document != nil && !document.done && i+1 < len(rec.lines) {
				next := rec.lines[i+1]
				if _, _, _, ok := traceMarker(strings.TrimSpace(next.text)); ok {
					break
				}
				if commentRx.MatchString(strings.TrimSpace(next.text)) {
					break
				}
				captureBody(&document, next.text, next.line)
				i++
			}
		}
		raw := value
		if document != nil {
			if trimmedBody := strings.TrimSpace(document.raw); trimmedBody != "" {
				raw = trimmedBody
			}
			format = document.format
		}
		if raw == "" {
			continue
		}
		if label == "" {
			if message != nil && message.Code != "" {
				label = message.Code
			} else if side == "input" {
				label = "Input"
			} else {
				label = "Output"
			}
		}
		entry := TraceValue{Line: item.line, Label: label, Raw: raw, Format: format}
		switch side {
		case "input":
			step.Input = append(step.Input, entry)
		case "output":
			step.Output = append(step.Output, entry)
		default:
			step.Config = append(step.Config, entry)
		}
	}
}

var envelopeKindRx = regexp.MustCompile(`(?i)<(?:[\w.-]+:)?(Request|Response)\b`)

type traceLine struct {
	line int
	raw  string
	text string
}

type traceRecordLines struct {
	line  int
	lines []traceLine
}

// BuildClassTrace reads one request's own lines and turns them into the steps a
// reader follows. It only reads the selected source, on demand.
func BuildClassTrace(flow *Flow, source string, numbers []int, text string) []TraceStep {
	events := map[int][]*Event{}
	issues := map[int]*Event{}
	for _, event := range flow.Events {
		for _, ref := range event.Refs {
			if ref.Source != source {
				continue
			}
			seen := map[int]bool{}
			for _, line := range []int{ref.Line, ref.PayloadLine} {
				if line == 0 || seen[line] {
					continue
				}
				seen[line] = true
				events[line] = append(events[line], event)
			}
		}
	}
	for _, issue := range flow.Issues {
		for _, ref := range issue.Refs {
			if ref.Source == source {
				issues[ref.Line] = issue
			}
		}
	}
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	var steps []TraceStep
	var step *TraceStep
	var record *traceRecordLines
	flush := func() {
		if record != nil && step != nil {
			step.Records++
			addTraceEvidence(step, record, events)
			record = nil
		}
	}
	for i, number := range numbers {
		if i >= len(lines) {
			break
		}
		raw := lines[i]
		header := logHeader(strings.TrimSpace(raw), nil)
		message := raw
		newRecord := header != nil || i == 0 || number != numbers[i-1]+1
		if !newRecord {
			if record != nil {
				record.lines = append(record.lines, traceLine{line: number, raw: raw, text: message})
			}
			if issue, ok := issues[number]; ok && step != nil {
				step.Issues = append(step.Issues, issue)
			}
			continue
		}
		flush()
		if header != nil && flow.Scope == "" && header.thread != flow.Thread {
			continue
		}
		source := raw
		if header != nil {
			source = header.message
		}
		name, method, originText, activity := traceOrigin(source)
		message = originText
		if header != nil && header.component != "" {
			name = header.component
		}
		var thread, spanID string
		var at *int64
		if header != nil {
			thread, at = header.thread, header.time
			spanID = header.trace.SpanID
		}
		if step == nil || name == "" || step.Name != name || activity != "" || step.Thread != thread ||
			(flow.Scope != "" && step.SpanID != spanID) {
			steps = append(steps, TraceStep{Name: name, Activity: activity, Thread: thread, SpanID: spanID, Time: at, Line: number,
				Input: []TraceValue{}, Output: []TraceValue{}, Config: []TraceValue{}})
			step = &steps[len(steps)-1]
		}
		if method != "" && !containsString(step.Methods, method) {
			step.Methods = append(step.Methods, method)
		}
		record = &traceRecordLines{line: number}
		record.lines = append(record.lines, traceLine{line: number, raw: raw, text: message})
		if issue, ok := issues[number]; ok {
			step.Issues = append(step.Issues, issue)
		}
	}
	flush()
	for i := range steps {
		step := &steps[i]
		if step.Input == nil {
			step.Input = []TraceValue{}
		}
		if step.Output == nil {
			step.Output = []TraceValue{}
		}
		if step.Config == nil {
			step.Config = []TraceValue{}
		}
		if step.Issues == nil {
			step.Issues = []*Event{}
		}
	}
	return steps
}
