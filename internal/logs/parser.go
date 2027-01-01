// Package logs reads EJB gateway and integration logs the way Flowline does:
// it groups messages by thread, request and async id, and keeps the evidence
// needed to explain one request.
package logs

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Event is one thing the log says: a message, a response, a setting, a
// decision or an exception. Payloads are held by id, never by text.
type Event struct {
	Kind          string   `json:"kind"`
	Line          int      `json:"line,omitempty"`
	Time          *int64   `json:"time,omitempty"`
	Thread        string   `json:"thread,omitempty"`
	Request       string   `json:"request,omitempty"`
	Async         string   `json:"async,omitempty"`
	Code          string   `json:"code,omitempty"`
	Caller        string   `json:"caller,omitempty"`
	Service       string   `json:"service,omitempty"`
	Sender        string   `json:"sender,omitempty"`
	Receiver      string   `json:"receiver,omitempty"`
	ReceiverLink  bool     `json:"receiverLinked,omitempty"`
	SenderLink    bool     `json:"senderLinked,omitempty"`
	Status        string   `json:"status,omitempty"`
	StatusMessage string   `json:"statusMessage,omitempty"`
	ClientURL     string   `json:"clientUrl,omitempty"`
	TraceID       string   `json:"traceId,omitempty"`
	SpanID        string   `json:"spanId,omitempty"`
	ParentSpanID  string   `json:"parentSpanId,omitempty"`
	Inferred      bool     `json:"inferred,omitempty"`
	Causes        []string `json:"causes,omitempty"`
	Site          string   `json:"site,omitempty"`
	HTTP          string   `json:"http,omitempty"`
	ExceptionID   string   `json:"exceptionId,omitempty"`
	Direction     string   `json:"direction,omitempty"`
	Name          string   `json:"name,omitempty"`
	Value         string   `json:"value,omitempty"`
	Category      string   `json:"category,omitempty"`
	Component     string   `json:"component,omitempty"`
	Description   string   `json:"description,omitempty"`
	Endpoint      string   `json:"endpoint,omitempty"`
	Source        string   `json:"source,omitempty"`
	RouteLine     int      `json:"routeLine,omitempty"`
	PayloadLine   int      `json:"payloadLine,omitempty"`
	URLLine       int      `json:"urlLine,omitempty"`
	RequestLine   int      `json:"requestLine,omitempty"`
	Payload       *Payload `json:"payload,omitempty"`
	Refs          []Ref    `json:"refs,omitempty"`
}

// Payload is what a message carried. Raw stays in memory and reaches the
// window only when the reader asks for it.
type Payload struct {
	Format  string `json:"format"`
	Raw     string `json:"raw,omitempty"`
	Line    int    `json:"line"`
	Linked  bool   `json:"linked,omitempty"`
	ID      int    `json:"id"`
	ValueID int    `json:"valueId"`
	Source  string `json:"source,omitempty"`
}

// Ref is one physical place an event was read from.
type Ref struct {
	Source      string `json:"source"`
	Line        int    `json:"line"`
	RouteLine   int    `json:"routeLine,omitempty"`
	URLLine     int    `json:"urlLine,omitempty"`
	RequestLine int    `json:"requestLine,omitempty"`
	PayloadLine int    `json:"payloadLine,omitempty"`
}

// Stats counts the lines that could not be linked to a request.
type Stats struct {
	Unlinked       int `json:"unlinked,omitempty"`
	UnlinkedConfig int `json:"unlinkedConfig,omitempty"`
}

// RecordInfo describes a physical record for the source index.
type RecordInfo struct {
	Line      int    `json:"line"`
	Thread    string `json:"thread,omitempty"`
	Trace     Trace  `json:"trace"`
	Time      *int64 `json:"time,omitempty"`
	Component string `json:"component,omitempty"`
	Level     string `json:"level,omitempty"`

	scope *scopeRanges
}

type ids struct{ request, async string }

type configBlock struct {
	description string
	component   string
	endpoint    string
}

type record struct {
	line        int
	time        *int64
	thread      string
	level       string
	mccID       string
	component   string
	trace       Trace
	json        bool
	plain       bool
	message     *Event
	body        *body
	settings    []*Event
	configBlock *configBlock
	contextIDs  *ids
	causes      []string
	fault       string
	faultLine   int
	exceptionID string
	excIDLine   int
	site        string
	http        string
	failure     bool
	ids         ids
}

type routeTarget struct {
	caller    string
	service   string
	routeLine int
}

type endpoint struct {
	traceID string
	peer    string
	time    *int64
	line    int
	url     string
}

// Parser reads one source file line by line and reports the events it finds.
type Parser struct {
	Out      func(*Event)
	Stats    *Stats
	OnRecord func(RecordInfo)

	record    *record
	lastRoute *routeTarget
	active    map[string][]*Event
	endpoints map[string]endpoint
}

// NewParser builds a parser that reports every event it reads.
func NewParser(out func(*Event), stats *Stats) *Parser {
	if stats == nil {
		stats = &Stats{}
	}
	return &Parser{Out: out, Stats: stats, active: map[string][]*Event{}, endpoints: map[string]endpoint{}}
}

var (
	jbossPrefixRx = regexp.MustCompile(`^\[(\d{1,2})/(\d{1,2})/(\d{2,4}) (\d{1,2}):(\d\d):(\d\d)[:.](\d{3}) ([^\]]+)\]\s+`)
	levelWordRx   = regexp.MustCompile(`^\S+\s+(?:[1-9IEWAF]|FINE(?:R|ST)?|INFO|DEBUG|TRACE|WARN(?:ING)?|SEVERE|ERROR|FATAL)\b`)
	mccRx         = regexp.MustCompile(`^(\d\d?)-([A-Za-z]{3})-(\d{4}) (\d\d):(\d\d):(\d\d)\.(\d{3}) (\w+)\s+\[([^\]]+)\]\s+([\w-]+)`)
	isoRx         = regexp.MustCompile(`^(\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?)\s+(.*)`)
	logfmtRx      = regexp.MustCompile(`(?i)^(?:level|time|ts|timestamp|severity|thread)\s*=`)
	plainLevelRx  = regexp.MustCompile(`(?i)^(TRACE|DEBUG|INFO|WARN|ERROR|FATAL|SEVERE)\s+(?:\[([^\]]+)\])?`)
	startsTraceRx = regexp.MustCompile(`(?i)^\[?(?:otel\.)?(?:trace[. _-]?id|traceparent)\s*[:=]`)
	threadFieldRx = regexp.MustCompile(`\bthread=(?:"([^"]+)"|([^\s]+))`)
	logTimeRx     = regexp.MustCompile(`\b(?:time|ts|timestamp)="?([^\s"]+)`)
	logLevelRx    = regexp.MustCompile(`(?i)(?:^|\b(?:level|severity)="?)(ERROR|FATAL|SEVERE)\b`)
	isoThreadRx   = regexp.MustCompile(`\[([^\]]+)\]`)
	componentRx   = regexp.MustCompile(`^\[?([\w.$]+)\]?\s+(?:FINE(?:R|ST)?|INFO|WARN(?:ING)?|DEBUG|TRACE|ERROR|SEVERE|FATAL)\b`)
	commentRx     = regexp.MustCompile(`^#{3,}`)
	businessRx    = regexp.MustCompile(`(?i)\b(Request|Response) Message Business Info:.*?\bMsg Code:\s*([\w.-]{1,96})`)
	configMapRx   = regexp.MustCompile(`(?i)^[^<{\[]*\b[\w.$]*config(?:uration)?\s*[:=]*\s*[\[{]`)
	directionRx   = regexp.MustCompile(`(?i)(?:^|\s(?:INFO|FINE|DEBUG|TRACE|WARN)\s+(?:[\w.$]+\s+[\w$]+(?:\(\))?\s+)?)(?:Message|Response|Request) (received by|sent by|sent to|received from) ([a-z][a-z0-9 ._-]{0,95})[.:\s]*$`)
	exceptionRx   = regexp.MustCompile(`^(?:Caused by:\s*|Suppressed:\s*)?(?:[\w$]+\.)*([A-Z][\w$]{0,99}(?:Exception|Error|Fault))(?:$|:|\s+$)`)
	causeTailRx   = regexp.MustCompile(`\b([A-Z][\w$]{0,99}(?:Exception|Error|Fault))(?:$|:|\s+$)`)
	levelPrefixRx = regexp.MustCompile(`^(?:(\[?[\w.$-]+\]?)\s+)?(SEVERE|ERROR|FATAL|E)\b`)
	levelNameRx   = regexp.MustCompile(`(?i)^(?:INFO|DEBUG|TRACE|WARN(?:ING)?|FINE(?:R|ST)?|CONFIG)$`)
	failureRx     = regexp.MustCompile(`(?i)\b(?:failed|failure|timed out|timeout occurred|connection refused|unhandled exception|unable to|could not connect|rolled back)\b`)
	failureFalse  = regexp.MustCompile(`(?i)^\s*[:=]\s*(?:false|0|none|null)\b`)
	faultUIDRx    = regexp.MustCompile(`(?i)\bException UID:\s*([^\s,]+)`)
	httpCodeRx    = regexp.MustCompile(`(?i)HTTP (?:error code|status)\s*:\s*(\d{3})`)
	siteRx        = regexp.MustCompile(`\(([\w$]+\.java:\d+)\)`)
	requestUIDRx  = regexp.MustCompile(`(?i)Request UID:\s*([^\s,]+)`)
	asyncUIDRx    = regexp.MustCompile(`(?i)Async UID:\s*([^\s,]+)`)
	invalidUIDRx  = regexp.MustCompile(`(?i)^(?:null|undefined|n\/?a|none|-)$`)
	uidShapeRx    = regexp.MustCompile(`^[\w-]{1,96}$`)
	httpURLRx     = regexp.MustCompile(`(?i)^https?://`)
	zoneRx        = regexp.MustCompile(`^(?:GMT|UTC)?([+-])(\d\d):?(\d\d)$`)
	walletPeerRx  = regexp.MustCompile(`(?i)^wallet(?:$|[ ._-]*connector$|(?:webservice|service)?(?:client)?connector$)`)
	gatewayPeerRx = regexp.MustCompile(`(?i)^gateway$`)
	bySuffixRx    = regexp.MustCompile(`(?i)by$`)
	statusRx      = regexp.MustCompile(`(?i)\bStatus code:\s*\(?(-?\d{1,12})\)?\s*(.*)$`)
	statusStopRx  = regexp.MustCompile(`(?i)\s*,?\s*(?:Request UID|Async UID|Payload|Body|Receiver(?: Code)?)\s*:`)
	statusMsgRx   = regexp.MustCompile(`(?i)^[,:\s-]*(?:status\s+)?message\s*[:=]\s*`)
	receiverRx    = regexp.MustCompile(`(?i)\bReceiver(?: Code)?\s*[:=]\s*([\w.-]{1,96})`)
	skipRuleRx    = regexp.MustCompile(`(?i)\bWill Skip (DebitAddRq) as enforced by Dummy Debit Rule\b`)
	sentURLRx     = regexp.MustCompile(`(?i)\b(?:Message|Request) sent to ([\w .-]{1,96}?)\s+URL\s*[:=]\s*(\S+)`)
	fraudReqRx    = regexp.MustCompile(`(?i)FraudEngine Request\s*:`)
)

// splitThread separates the worker name from the rest of a JBoss line. The
// thread ends at two spaces or before "<logger> <LEVEL>".
func splitThread(rest string) (string, string) {
	for i := 1; i <= len(rest); i++ {
		if strings.HasPrefix(rest[i:], "  ") {
			return rest[:i], strings.TrimSpace(rest[i:])
		}
		if i < len(rest) && isSpaceByte(rest[i]) && levelWordRx.MatchString(rest[i+1:]) {
			return rest[:i], strings.TrimSpace(rest[i:])
		}
	}
	return rest, ""
}

// failureLevel reads an explicit error level from a message.
func failureLevel(message string) string {
	m := levelPrefixRx.FindStringSubmatch(message)
	if m == nil {
		return ""
	}
	if m[1] != "" && levelNameRx.MatchString(strings.Trim(m[1], "[]")) {
		return ""
	}
	return m[2]
}

// failureText reports failure wording that is not negated by a false value.
func failureText(text string) bool {
	for _, m := range failureRx.FindAllStringIndex(text, -1) {
		if !failureFalse.MatchString(text[m[1]:]) {
			return true
		}
	}
	return false
}

func zoneOffset(zone string) int {
	switch zone {
	case "EET":
		return 120
	case "EEST":
		return 180
	}
	if m := zoneRx.FindStringSubmatch(zone); m != nil {
		sign := 1
		if m[1] == "-" {
			sign = -1
		}
		h, _ := strconv.Atoi(m[2])
		mi, _ := strconv.Atoi(m[3])
		return sign * (h*60 + mi)
	}
	return 0
}

func timestamp(month, day, year, hour, minute, second, milli, zone string) int64 {
	minutes := zoneOffset(zone)
	y, _ := strconv.Atoi(year)
	if len(year) == 2 {
		y += 2000
	}
	mo, _ := strconv.Atoi(month)
	d, _ := strconv.Atoi(day)
	h, _ := strconv.Atoi(hour)
	mi, _ := strconv.Atoi(minute)
	s, _ := strconv.Atoi(second)
	ms, _ := strconv.Atoi(milli)
	return time.Date(y, time.Month(mo), d, h, mi-minutes, s, ms*int(time.Millisecond), time.UTC).UnixMilli()
}

func uid(value string) string {
	if value == "" || invalidUIDRx.MatchString(value) {
		return ""
	}
	if uidShapeRx.MatchString(value) {
		return strings.ToLower(value)
	}
	return ""
}

func readIDs(text string, target *ids) {
	if m := requestUIDRx.FindStringSubmatch(text); m != nil {
		if id := uid(m[1]); id != "" {
			target.request = id
		}
	}
	if m := asyncUIDRx.FindStringSubmatch(text); m != nil {
		if id := uid(m[1]); id != "" {
			target.async = id
		}
	}
}

// clientEndpoint keeps only what identifies the endpoint: URL credentials,
// query strings and fragments never reach a summary or the search index.
func clientEndpoint(value string) string {
	if !httpURLRx.MatchString(value) {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + u.Path
}

func ptr(v int64) *int64 { return &v }

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// logHeader reads one physical line's own metadata.
func logHeader(text string, previous *record) *header {
	if strings.HasPrefix(text, "{") {
		if h, ok := jsonHeader(text, previous != nil && previous.json); ok {
			return h
		}
		return nil
	}
	startsTrace := startsTraceRx.MatchString(text)
	var metadata Trace
	var hasMetadata bool
	if ids, cleaned, ok := tracePrefix(text); ok {
		metadata, hasMetadata = ids, true
		text = strings.TrimSpace(cleaned)
	}
	if strings.HasPrefix(text, "[") {
		if m := jbossPrefixRx.FindStringSubmatch(text); m != nil {
			thread, message := splitThread(text[len(m[0]):])
			h := &header{time: ptr(timestamp(m[1], m[2], m[3], m[4], m[5], m[6], m[7], strings.TrimSpace(m[8]))), thread: strings.TrimSpace(thread), message: message}
			h.level = failureLevel(message)
			if hasMetadata {
				h.trace = metadata
			}
			return h
		}
	}
	if m := mccRx.FindStringSubmatch(text); m != nil && strings.Contains("0123456789", string(text[0])) {
		month := strings.Index("JanFebMarAprMayJunJulAugSepOctNovDec", m[2])/3 + 1
		h := &header{
			time:    ptr(timestamp(strconv.Itoa(month), m[1], m[3], m[4], m[5], m[6], m[7], "EET")),
			thread:  m[9],
			mccID:   uid(m[10]),
			message: strings.TrimSpace(text[len(m[0]):]),
		}
		if m[8] == "ERROR" || m[8] == "FATAL" {
			h.level = m[8]
		}
		if hasMetadata {
			h.trace = metadata
		}
		return h
	}
	if m := isoRx.FindStringSubmatch(text); m != nil {
		h := &header{message: strings.TrimSpace(m[2])}
		if t, err := parseStamp(m[1]); err == nil {
			h.time = ptr(t)
		}
		if tm := isoThreadRx.FindStringSubmatch(m[2]); tm != nil {
			h.thread = strings.TrimSpace(tm[1])
		}
		h.level = failureLevel(m[2])
		if hasMetadata {
			h.trace = metadata
		}
		return h
	}
	logfmt := logfmtRx.MatchString(text)
	plain := plainLevelRx.FindStringSubmatch(text)
	// A separate MDC line can describe the preceding JBoss record.
	if startsTrace && text == "" && previous != nil && previous.thread != "" && previous.trace.Empty() && previous.message == nil {
		return nil
	}
	if !startsTrace && !logfmt && !(plain != nil && (hasMetadata || (previous != nil && previous.plain))) {
		return nil
	}
	if logfmt && !hasMetadata && previous != nil && previous.thread != "" && previous.trace.Empty() && !previous.plain {
		return nil
	}
	h := &header{plain: true, message: text}
	if m := threadFieldRx.FindStringSubmatch(text); m != nil {
		h.thread = m[1]
		if h.thread == "" {
			h.thread = m[2]
		}
	} else if plain != nil && plain[2] != "" {
		h.thread = plain[2]
	}
	if m := logTimeRx.FindStringSubmatch(text); m != nil {
		if t, err := parseStamp(m[1]); err == nil {
			h.time = ptr(t)
		}
	}
	if m := logLevelRx.FindStringSubmatch(text); m != nil {
		h.level = m[1]
	}
	if hasMetadata {
		h.trace = metadata
	}
	return h
}

func parseStamp(s string) (int64, error) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z0700", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, strings.Replace(s, ",", ".", 1)); err == nil {
			return t.UnixMilli(), nil
		}
	}
	return 0, errBadStamp
}

var errBadStamp = &stampError{}

type stampError struct{}

func (*stampError) Error() string { return "unknown timestamp" }

// Consume reads one physical line. It must be called in file order.
func (p *Parser) Consume(raw string, line int) {
	text := strings.TrimSpace(raw)
	if text == "" || text[0] == '#' {
		if p.record != nil && p.record.body != nil && !p.record.body.done && !commentRx.MatchString(text) {
			captureBody(&p.record.body, raw, line)
		}
		return
	}
	// A standalone JSON body after an EJB business marker can itself have
	// fields named "message" or "traceId". Keep it inside the request.
	jsonBody := strings.HasPrefix(text, "{") &&
		(p.record != nil && p.record.body != nil && !p.record.body.done ||
			p.record != nil && p.record.message != nil && !p.record.json && p.record.body == nil)
	var h *header
	if !jsonBody {
		h = logHeader(text, p.record)
	}
	if h != nil {
		p.flush()
		p.lastRoute = nil
		p.record = &record{line: line, time: h.time, thread: h.thread, level: h.level, mccID: h.mccID}
		text = h.message
		p.record.trace = h.trace
		p.record.json = h.json
		p.record.plain = h.plain
		p.record.component = h.component
		if p.record.component == "" {
			if m := componentRx.FindStringSubmatch(text); m != nil {
				p.record.component = shortName(m[1])
			}
		}
	}
	// Keep the body separate from configuration, error and routing patterns.
	inBody := p.record != nil && p.record.body != nil && !p.record.body.done
	if h == nil && !inBody && !strings.HasPrefix(text, "{") {
		if ids, cleaned, ok := tracePrefix(text); ok {
			if p.record == nil {
				p.record = &record{line: line}
			}
			if p.record.trace.TraceID == "" || ids.TraceID == "" || p.record.trace.TraceID == ids.TraceID {
				p.record.trace = mergeTrace(p.record.trace, ids)
				text = strings.TrimSpace(cleaned)
			}
		}
	}
	var info []string
	if !inBody {
		info = businessRx.FindStringSubmatch(text)
	}
	// A configuration map can follow an explicit UID, which is also a common
	// payload prefix. Only a real map heading bypasses payload capture.
	configMap := !inBody && (p.record != nil && p.record.configBlock != nil && strings.HasPrefix(text, "[") || p.record != nil && p.record.configBlock != nil && strings.HasPrefix(text, "{") ||
		strings.Contains(strings.ToLower(text), "config") && configMapRx.MatchString(text))
	if p.record != nil && info == nil && !configMap && (inBody || !strings.HasPrefix(text, "at ")) {
		bodyText := raw
		if h != nil {
			bodyText = text
		}
		captureBody(&p.record.body, bodyText, line)
		if inBody || p.record.body != nil && p.record.body.line == line {
			if p.record.mccID != "" {
				return
			}
			if inBody {
				text = ""
			} else {
				text = p.record.body.prefix
			}
		}
	}
	if info == nil && text != "" {
		p.readContext(text, line)
	}
	if marker := directionRx.FindStringSubmatch(text); marker != nil {
		if p.record != nil && p.record.message != nil {
			p.flush()
			p.record = nil
		}
		if p.record == nil {
			p.record = &record{line: line}
		}
		p.lastRoute = routeOf(marker, line)
		return
	}
	if info != nil {
		if p.record != nil && p.record.message != nil {
			p.flush()
			p.record = nil
		}
		if p.record == nil {
			p.record = &record{line: line}
		}
		message := &Event{Kind: strings.ToLower(info[1]), Code: info[2], Line: line}
		if p.lastRoute != nil {
			message.Caller, message.Service, message.RouteLine = p.lastRoute.caller, p.lastRoute.service, p.lastRoute.routeLine
		} else {
			message.Caller, message.Service = "Client", "Unknown"
		}
		captureBody(&p.record.body, text, line)
		summary := text
		if p.record.body != nil && p.record.body.line == line {
			summary = p.record.body.prefix
		}
		var messageIDs ids
		readIDs(summary, &messageIDs)
		message.Request, message.Async = messageIDs.request, messageIDs.async
		if status := statusRx.FindStringSubmatch(summary); status != nil {
			message.Status = status[1]
			description := status[2]
			if i := statusStopRx.FindStringIndex(description); i != nil {
				description = description[:i[0]]
			}
			description = statusMsgRx.ReplaceAllString(description, "")
			description = strings.TrimSpace(description)
			if description != "" && !strings.EqualFold(description, "null") && !strings.EqualFold(description, "undefined") {
				message.StatusMessage = description
			}
		}
		if m := receiverRx.FindStringSubmatch(summary); m != nil {
			message.Receiver = m[1]
		}
		outbound := message.Caller == "Gateway" && message.Kind == "request"
		if outbound {
			p.takeEndpoint(message)
		}
		p.record.message = message
		p.record.configBlock = nil
		p.record.contextIDs = nil
		p.lastRoute = nil
		return
	}
	if strings.Contains(text, "<") {
		return
	}
	var cause []string
	if m := exceptionRx.FindStringSubmatch(text); m != nil {
		cause = m
	} else if p.record != nil && p.record.level != "" {
		cause = causeTailRx.FindStringSubmatch(text)
	}
	fault := ""
	if m := faultUIDRx.FindStringSubmatch(text); m != nil {
		fault = uid(m[1])
	}
	if p.record == nil && (cause != nil || fault != "") {
		p.record = &record{line: line}
	}
	if p.record == nil {
		return
	}
	if fault != "" {
		p.record.fault = "Exception"
		p.record.exceptionID = fault
		p.record.excIDLine = line
	}
	if cause != nil {
		if p.record.faultLine == 0 {
			p.record.faultLine = line
		}
		if len(p.record.causes) < 10 {
			p.record.causes = append(p.record.causes, cause[1])
		}
	}
	if p.record.level == "SEVERE" && failureText(text) {
		p.record.failure = true
	}
	if p.record.fault != "" || p.record.level != "" || len(p.record.causes) > 0 || strings.HasPrefix(text, "Business Info:") {
		readIDs(text, &p.record.ids)
		if p.record.http == "" {
			if m := httpCodeRx.FindStringSubmatch(text); m != nil {
				p.record.http = m[1]
			}
		}
		if strings.HasPrefix(text, "at ") && p.record.site == "" {
			if m := siteRx.FindStringSubmatch(text); m != nil {
				p.record.site = m[1]
			}
		}
	}
}

func mergeTrace(a, b Trace) Trace {
	if b.TraceID != "" {
		a.TraceID = b.TraceID
	}
	if b.SpanID != "" {
		a.SpanID = b.SpanID
	}
	if b.ParentSpanID != "" {
		a.ParentSpanID = b.ParentSpanID
	}
	return a
}

func routeOf(m []string, line int) *routeTarget {
	peer := strings.TrimSpace(m[2])
	label := peer
	switch {
	case walletPeerRx.MatchString(peer):
		label = peer + " (Source of Fund)"
	case gatewayPeerRx.MatchString(peer):
		label = "Gateway"
	}
	caller := "Gateway"
	if bySuffixRx.MatchString(m[1]) {
		caller = "Client"
	}
	return &routeTarget{caller: caller, service: label, routeLine: line}
}

func (p *Parser) emit(e *Event) {
	if p.record != nil && !p.record.trace.Empty() {
		e.TraceID = p.record.trace.TraceID
		e.SpanID = p.record.trace.SpanID
		e.ParentSpanID = p.record.trace.ParentSpanID
	}
	p.Out(e)
}

func (p *Parser) sameTrace(e *Event) bool {
	cur := p.record.trace.TraceID
	return cur == "" || e.TraceID == "" || cur == e.TraceID
}

func (p *Parser) takeEndpoint(e *Event) { p.takeEndpointFor(e, e.Service) }

func (p *Parser) takeEndpointFor(e *Event, service string) {
	thread := p.record.thread
	logged, ok := p.endpoints[thread]
	delete(p.endpoints, thread)
	if !ok || thread == "" {
		return
	}
	if logged.traceID != "" && p.record.trace.TraceID != "" && logged.traceID != p.record.trace.TraceID {
		return
	}
	if p.record.time == nil || logged.time == nil || *p.record.time < *logged.time || *p.record.time-*logged.time > 10000 {
		return
	}
	peer := strings.ReplaceAll(strings.ToLower(service), " (source of fund)", "")
	if logged.peer != peer {
		return
	}
	e.ClientURL = logged.url
	e.URLLine = logged.line
}

func (p *Parser) track(e *Event) {
	thread := p.record.thread
	if thread == "" {
		return
	}
	stack := p.active[thread]
	if e.Kind == "request" {
		if e.Caller == "Client" || e.Caller == "MCC" {
			stack = nil
		}
		stack = append(stack, e)
		if len(stack) > 16 {
			stack = stack[len(stack)-16:]
		}
		p.active[thread] = stack
		return
	}
	index := -1
	for i := len(stack) - 1; i >= 0; i-- {
		item := stack[i]
		if !p.sameTrace(item) {
			continue
		}
		if item.Request != "" && e.Request != "" {
			if item.Request == e.Request {
				index = i
			}
		} else if item.Caller == e.Caller && item.Service == e.Service &&
			codeRequestSuffixRx.ReplaceAllString(item.Code, "") == codeReplySuffixRx.ReplaceAllString(e.Code, "") {
			index = i
		}
		if index >= 0 {
			break
		}
	}
	if index >= 0 {
		stack = append(stack[:index], stack[index+1:]...)
	}
	if len(stack) == 0 || e.Caller == "Client" || e.Caller == "MCC" {
		delete(p.active, thread)
		return
	}
	p.active[thread] = stack
}

func (p *Parser) activeRequest() *Event {
	stack := p.active[p.record.thread]
	if len(stack) == 0 {
		return nil
	}
	current := stack[len(stack)-1]
	if !p.sameTrace(current) || p.record.time == nil || current.Time == nil {
		return nil
	}
	if *p.record.time < *current.Time || *p.record.time-*current.Time > 60000 {
		return nil
	}
	return current
}

func (p *Parser) setting(fields *Event) {
	rec := p.record
	var current *ids
	switch {
	case rec.contextIDs != nil:
		current = rec.contextIDs
	case rec.message != nil:
		if rec.message.Kind == "request" {
			current = &ids{request: rec.message.Request, async: rec.message.Async}
		}
	default:
		if req := p.activeRequest(); req != nil {
			current = &ids{request: req.Request, async: req.Async}
		}
	}
	inferred := rec.contextIDs == nil
	if current == nil || (current.request == "" && current.async == "") {
		if rec.trace.TraceID == "" && !(rec.thread != "" && current != nil) {
			p.Stats.UnlinkedConfig++
			return
		}
	}
	fields.Time = rec.time
	fields.Line = rec.line
	fields.Thread = rec.thread
	if current != nil {
		fields.Request, fields.Async = current.request, current.async
	}
	fields.Inferred = inferred
	if rec.message != nil {
		rec.settings = append(rec.settings, fields)
		return
	}
	p.emit(fields)
}

func (p *Parser) readContext(text string, line int) {
	rec := p.record
	if rec == nil {
		return
	}
	if m := sentURLRx.FindStringSubmatch(text); m != nil && rec.thread != "" && rec.time != nil {
		if target := clientEndpoint(m[2]); target != "" {
			p.endpoints[rec.thread] = endpoint{traceID: rec.trace.TraceID, peer: strings.ToLower(strings.TrimSpace(m[1])), time: rec.time, line: line, url: target}
		} else {
			delete(p.endpoints, rec.thread)
		}
	}
	var got ids
	readIDs(text, &got)
	if got.request != "" || got.async != "" {
		rec.contextIDs = &got
	}
	readSettings(p, rec, text, line)
	for _, field := range contextFields {
		m := field.rx.FindStringSubmatch(text)
		if m == nil || strings.EqualFold(m[1], "null") || strings.EqualFold(m[1], "undefined") || strings.EqualFold(m[1], "none") || strings.EqualFold(m[1], "n/a") {
			continue
		}
		p.setting(&Event{Kind: "config", Category: "Observed context", Name: field.name, Value: m[1], Component: rec.component})
	}
	if m := skipRuleRx.FindStringSubmatch(text); m != nil {
		fields := &Event{Kind: "decision", Name: m[1], Value: "Skipped by Dummy Debit Rule"}
		var current *ids
		switch {
		case rec.contextIDs != nil:
			current = rec.contextIDs
		case rec.message != nil:
			if rec.message.Kind == "request" {
				current = &ids{request: rec.message.Request, async: rec.message.Async}
			}
		default:
			if req := p.activeRequest(); req != nil {
				current = &ids{request: req.Request, async: req.Async}
			}
		}
		if current != nil && (current.request != "" || current.async != "" || rec.thread != "") {
			fields.Time, fields.Line, fields.Thread = rec.time, line, rec.thread
			fields.Request, fields.Async = current.request, current.async
			fields.Inferred = rec.contextIDs == nil
			if rec.message != nil {
				rec.settings = append(rec.settings, fields)
			} else {
				p.emit(fields)
			}
		}
	}
}

func (p *Parser) finishBody() {
	rec := p.record
	if rec.body == nil {
		return
	}
	payload := &Payload{Format: rec.body.format, Raw: strings.TrimSpace(rec.body.raw), Line: rec.body.line}
	if rec.mccID != "" && rec.body.format == "XML" {
		extractXML(rec, payload.Raw, rec.body.line)
	}
	if rec.mccID == "" && rec.body.format == "XML" && rec.thread != "" && rec.time != nil {
		code := xmlField(rec.body.raw, "MsgCode")
		request := uid(xmlField(rec.body.raw, "RqUID"))
		for _, name := range []string{"Sender", "Receiver"} {
			value := xmlField(rec.body.raw, name)
			if code != "" && request != "" && value != "" {
				key := strings.ToLower(name)
				event := &Event{Kind: key + "-observation", Line: rec.body.line, Time: rec.time, Thread: rec.thread, Request: request, Code: code}
				if key == "sender" {
					event.Sender = value
				} else {
					event.Receiver = value
				}
				p.emit(event)
			}
		}
	}
	id := rec.body.identity()
	request := uid(id.request)
	async := uid(id.async)
	switch {
	case rec.message != nil:
		if (request == "" || request == rec.message.Request) &&
			(async == "" || rec.message.Async == "" || async == rec.message.Async) &&
			(id.code == "" || id.code == rec.message.Code) &&
			(id.kind == "" || id.kind == rec.message.Kind) {
			rec.message.Payload = payload
		}
	case request != "" && (id.code != "" || id.kind != ""):
		p.emit(&Event{Kind: "payload-observation", Request: request, Async: async, Thread: rec.thread, Time: rec.time,
			Line: rec.body.line, Code: id.code, Direction: id.kind, Payload: payload})
	case fraudReqRx.MatchString(rec.body.prefix) && rec.body.format == "JSON":
		// These JSON records carry no correlation id. Never guess a response
		// on another worker or count a body as a confirmed integration.
		if current := p.activeRequest(); current != nil {
			event := &Event{Kind: "payload", Direction: "request", Code: "FraudEngine", Service: "FraudEngine",
				Caller: "Gateway", Inferred: true, Request: current.Request, Async: current.Async,
				Thread: rec.thread, Time: rec.time, Line: rec.body.line, Payload: payload}
			p.takeEndpointFor(event, "FraudEngine")
			p.emit(event)
		}
	}
}

func (p *Parser) flush() {
	rec := p.record
	if rec == nil {
		return
	}
	if p.OnRecord != nil {
		info := RecordInfo{Line: rec.line, Thread: rec.thread, Trace: rec.trace, Time: rec.time, Component: rec.component, Level: rec.level}
		p.OnRecord(info)
	}
	p.finishBody()
	if rec.message != nil && (rec.thread != "" || rec.message.Request != "" || rec.message.Async != "" || !rec.trace.Empty()) {
		rec.message.Time = rec.time
		rec.message.Thread = rec.thread
		p.emit(rec.message)
		p.track(rec.message)
	}
	for _, setting := range rec.settings {
		p.emit(setting)
	}
	if len(rec.causes) == 0 && rec.fault == "" && rec.site == "" && !httpFailureRx.MatchString(rec.http) &&
		(rec.level == "" || rec.level == "SEVERE" && !rec.failure) {
		return
	}
	current := p.activeRequest()
	explicit := rec.ids.request
	if explicit == "" && rec.message != nil {
		explicit = rec.message.Request
	}
	if explicit == "" {
		explicit = rec.mccID
	}
	inferred := explicit == "" && rec.ids.async == "" && current != nil
	request := explicit
	if request == "" && inferred {
		request = current.Request
	}
	async := rec.ids.async
	if async == "" && rec.message != nil {
		async = rec.message.Async
	}
	if async == "" && inferred {
		async = current.Async
	}
	if request == "" && async == "" && rec.trace.Empty() && !inferred && !(rec.thread != "" && rec.message != nil) {
		p.Stats.Unlinked++
		return
	}
	line := rec.faultLine
	if line == 0 {
		line = rec.excIDLine
	}
	if line == 0 {
		line = rec.line
	}
	code := ""
	if len(rec.causes) > 0 {
		code = rec.causes[0]
	} else if rec.fault != "" {
		code = rec.fault
	} else if rec.level != "" {
		code = rec.level
	} else {
		code = "HTTP " + rec.http
	}
	event := &Event{Kind: "exception", Time: rec.time, Line: line, Request: request, Async: async,
		Inferred: inferred, Thread: rec.thread, Code: code, Site: rec.site,
		HTTP: rec.http, ExceptionID: rec.exceptionID}
	if len(rec.causes) > 1 {
		event.Causes = rec.causes[1:]
	}
	if inferred && request == "" && current != nil {
		event.RequestLine = current.Line
	}
	if current != nil && current.Request == request {
		event.Service = current.Service
	}
	p.emit(event)
}

var httpFailureRx = regexp.MustCompile(`^[45]\d\d$`)

// Finish flushes the last record of the file.
func (p *Parser) Finish() { p.flush() }

func xmlField(text, tag string) string {
	rx := regexp.MustCompile(`(?i)<(?:\w+:)?` + tag + `>\s*([\w.-]{1,96})\s*<`)
	return firstSub(rx, text)
}

func extractXML(rec *record, text string, line int) {
	code := xmlField(text, "MsgCode")
	if code != "" && (codeRequestSuffixRx.MatchString(code) || codeReplySuffixRx.MatchString(code)) {
		kind := "request"
		if codeReplySuffixRx.MatchString(code) {
			kind = "response"
		}
		rec.message = &Event{Line: line, Code: code, Kind: kind, Caller: "MCC", Service: "Gateway"}
	}
	event := rec.message
	if event == nil {
		return
	}
	if event.Request == "" {
		event.Request = uid(xmlField(text, "RqUID"))
	}
	if event.Async == "" {
		event.Async = uid(xmlField(text, "AsyncRqUID"))
	}
	if event.Sender == "" {
		event.Sender = xmlField(text, "Sender")
	}
	if event.Receiver == "" {
		event.Receiver = xmlField(text, "Receiver")
	}
	if status := xmlField(text, "StatusCode"); status != "" && allDigits(status) && event.Status == "" {
		event.Status = status
	}
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
