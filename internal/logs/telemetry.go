package logs

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Trace holds the explicit OpenTelemetry identifiers a log record carries.
// Only logging context is evidence: a payload or a stack frame that merely
// looks like a trace id is never read as one.
type Trace struct {
	TraceID      string `json:"traceId,omitempty"`
	SpanID       string `json:"spanId,omitempty"`
	ParentSpanID string `json:"parentSpanId,omitempty"`
}

// Empty reports whether the record carries no explicit trace context.
func (t Trace) Empty() bool { return t.TraceID == "" && t.SpanID == "" }

var (
	traceKeyRx    = regexp.MustCompile(`(?i)\b(?:trace[._ -]?id|span[._ -]?id|traceparent)\b`)
	traceFieldRx  = regexp.MustCompile(`(?i)\b(?:otel[.])?(parent[. _-]?span[. _-]?id|span[. _-]?id|trace[._ -]?id|traceparent)["']?\s*[:=]\s*["']?([\w-]+)["']?`)
	traceparentRx = regexp.MustCompile(`(?i)^00-([\da-f]{32})-([\da-f]{16})-[\da-f]{2}$`)
	traceFlagsRx  = regexp.MustCompile(`(?i)\btrace[_ .-]?flags\s*[:=]\s*[\da-f]{2}\b`)
	emptyGroupRx  = regexp.MustCompile(`\[\s*[,;\s]*\]|\{\s*[,;\s]*\}`)
	jsonShapeRx   = regexp.MustCompile(`(?i)"(?:timestamp|@timestamp|time|level|severityText|timeUnixNano|logger|message|msg|body)"\s*:`)
	severityRx    = regexp.MustCompile(`(?i)^(?:SEVERE|ERROR|FATAL)$`)
	keyStripRx    = strings.NewReplacer(".", "", " ", "", "_", "", "-", "")
)

type nameValue struct{ name, value string }

// validID accepts a lower-case hexadecimal id of the given width and rejects
// the all-zero id, which means "not set".
func validID(v string, n int) (string, bool) {
	if len(v) != n || !isHex(v) {
		return "", false
	}
	for i := 0; i < len(v); i++ {
		if v[i] != '0' {
			return strings.ToLower(v), true
		}
	}
	return "", false
}

func traceContext(entries []nameValue) (Trace, bool) {
	var t Trace
	var parent []string
	for _, e := range entries {
		name := strings.ToLower(e.name)
		name = strings.TrimPrefix(name, "otel.")
		name = keyStripRx.Replace(name)
		if name == "traceparent" {
			if m := traceparentRx.FindStringSubmatch(e.value); m != nil {
				if _, ok := validID(m[1], 32); ok {
					if _, ok := validID(m[2], 16); ok {
						parent = m
					}
				}
			}
			continue
		}
		switch name {
		case "traceid":
			if id, ok := validID(e.value, 32); ok {
				t.TraceID = id
			}
		case "spanid":
			if id, ok := validID(e.value, 16); ok {
				t.SpanID = id
			}
		case "parentspanid":
			if id, ok := validID(e.value, 16); ok {
				t.ParentSpanID = id
			}
		}
	}
	// traceparent names the upstream span, never a local span id.
	if parent != nil && (t.TraceID == "" || t.TraceID == parent[1]) {
		t.TraceID = parent[1]
		if t.ParentSpanID == "" {
			t.ParentSpanID = parent[2]
		}
	}
	return t, t.TraceID != "" || t.SpanID != ""
}

// tracePrefix removes the trace fields from the head of a log line and returns
// the identifiers they carried.
func tracePrefix(text string) (Trace, string, bool) {
	if !traceKeyRx.MatchString(text) {
		return Trace{}, text, false
	}
	body := bodyStart(text)
	head := text[:body]
	var entries []nameValue
	for _, m := range traceFieldRx.FindAllStringSubmatch(head, -1) {
		entries = append(entries, nameValue{m[1], m[2]})
	}
	ids, ok := traceContext(entries)
	if !ok {
		return Trace{}, text, false
	}
	clean := traceFieldRx.ReplaceAllString(head, "")
	clean = traceFlagsRx.ReplaceAllString(clean, "")
	clean = emptyGroupRx.ReplaceAllString(clean, "")
	return ids, clean + text[body:], true
}

// bodyStart finds where a payload begins in a log line, as Flowline does, so
// the fields in front of it stay available as context.
func bodyStart(text string) int {
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '<':
			j := i + 1
			if j < len(text) && text[j] == '?' {
				j++
			}
			if j < len(text) && (isLetter(text[j]) || text[j] == '_') {
				return i
			}
		case '{', '[':
			j := i + 1
			for j < len(text) && isSpaceByte(text[j]) {
				j++
			}
			if j >= len(text) {
				return i
			}
			if text[j] == '"' || text[j] == '{' {
				return i
			}
		}
	}
	return len(text)
}

// orderedObject keeps the key order of a JSON object, which decides precedence
// when the same trace field appears twice.
type orderedObject struct {
	keys []string
	vals map[string]json.RawMessage
}

func parseOrderedObject(text string) (*orderedObject, bool) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false
	}
	o := &orderedObject{vals: map[string]json.RawMessage{}}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, false
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, false
		}
		if _, seen := o.vals[key]; !seen {
			o.keys = append(o.keys, key)
		}
		o.vals[key] = raw
	}
	return o, true
}

func (o *orderedObject) get(names ...string) (json.RawMessage, bool) {
	for _, n := range names {
		if v, ok := o.vals[n]; ok {
			return v, true
		}
	}
	return nil, false
}

func (o *orderedObject) str(names ...string) (string, bool) {
	raw, ok := o.get(names...)
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func (o *orderedObject) entries() []nameValue {
	out := make([]nameValue, 0, len(o.keys))
	for _, k := range o.keys {
		var s string
		if err := json.Unmarshal(o.vals[k], &s); err == nil {
			out = append(out, nameValue{k, s})
		}
	}
	return out
}

// header is what a single log line says about itself, before the parser links
// it to a request.
type header struct {
	time      *int64
	thread    string
	level     string
	message   string
	component string
	mccID     string
	trace     Trace
	json      bool
	plain     bool
}

// jsonHeader reads a JSON log line. A JSON body that follows a business marker
// is kept inside that message instead, which the caller decides.
func jsonHeader(text string, afterJSON bool) (*header, bool) {
	if len(text) < 2 || text[0] != '{' || !strings.HasSuffix(text, "}") || !jsonShapeRx.MatchString(text) {
		return nil, false
	}
	o, ok := parseOrderedObject(text)
	if !ok {
		return nil, false
	}
	stamp, hasStamp := o.get("timestamp", "@timestamp", "time", "Timestamp")
	severity, hasSeverity := o.str("level", "severityText", "SeverityText", "severity")
	attrs, hasAttrs := o.get("attributes", "Attributes")
	var attrObj *orderedObject
	if hasAttrs {
		attrObj, _ = parseOrderedObject(string(attrs))
	}
	var entries []nameValue
	if attrObj != nil {
		entries = append(entries, attrObj.entries()...)
	}
	if mdc, ok := o.get("mdc"); ok {
		if m, ok := parseOrderedObject(string(mdc)); ok {
			entries = append(entries, m.entries()...)
		}
	}
	entries = append(entries, o.entries()...)
	ids, hasIDs := traceContext(entries)

	message, isString := o.str("message", "msg", "body", "Body")
	if !isString {
		if raw, ok := o.get("message", "msg", "body", "Body"); ok {
			if m, ok := parseOrderedObject(string(raw)); ok {
				if s, ok := m.str("stringValue"); ok {
					message, isString = s, true
				}
			}
		}
	}
	logger, hasLogger := o.str("loggerName", "logger", "log.logger")
	nano, hasNano := o.get("timeUnixNano")
	hasTime := hasStamp || hasNano
	if !hasTime && !hasSeverity && !hasLogger && !isString {
		return nil, false
	}
	if !hasIDs && !afterJSON && !(hasTime && (hasSeverity || hasLogger)) {
		return nil, false
	}
	var ms *int64
	if hasNano {
		var n json.Number
		if err := json.Unmarshal(nano, &n); err == nil {
			if f, err := strconv.ParseFloat(n.String(), 64); err == nil {
				v := int64(f / 1e6)
				ms = &v
			}
		}
	} else if hasStamp {
		ms = stampMillis(stamp)
	}
	thread, ok := o.str("thread", "threadName", "thread.name")
	if !ok && attrObj != nil {
		thread, _ = attrObj.str("thread.name")
	}
	h := &header{json: true, time: ms, thread: thread, component: shortName(logger), message: message, trace: ids}
	if hasSeverity && severityRx.MatchString(severity) {
		h.level = strings.ToUpper(severity)
	}
	return h, true
}

// stampMillis reads the time a JSON record carries, as written.
func stampMillis(raw json.RawMessage) *int64 {
	var num json.Number
	if err := json.Unmarshal(raw, &num); err == nil {
		if f, err := strconv.ParseFloat(num.String(), 64); err == nil {
			v := int64(f)
			return &v
		}
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z0700", "2006-01-02 15:04:05"} {
			if t, err := time.Parse(layout, s); err == nil {
				v := t.UnixMilli()
				return &v
			}
		}
	}
	return nil
}

func shortName(logger string) string {
	if logger == "" {
		return ""
	}
	if i := strings.LastIndex(logger, "."); i >= 0 {
		return logger[i+1:]
	}
	return logger
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return len(s) > 0
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\v' || c == '\f'
}
func isWordByte(c byte) bool {
	return isLetter(c) || c >= '0' && c <= '9' || c == '_'
}
