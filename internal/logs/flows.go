package logs

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Call is one request and the responses seen for it, on one worker.
type Call struct {
	Request       string   `json:"request,omitempty"`
	Messages      []*Event `json:"messages"`
	Caller        string   `json:"caller,omitempty"`
	Service       string   `json:"service,omitempty"`
	Receiver      string   `json:"receiver,omitempty"`
	ClientURL     string   `json:"clientUrl,omitempty"`
	Status        string   `json:"status,omitempty"`
	StatusMessage string   `json:"statusMessage,omitempty"`
	Complete      bool     `json:"complete"`
	Duration      *int64   `json:"duration,omitempty"`
}

// Flow is one invocation: the request that came in and everything it caused.
type Flow struct {
	ID           string   `json:"id"`
	Scope        string   `json:"scope,omitempty"`
	TraceID      string   `json:"traceId,omitempty"`
	SpanIDs      []string `json:"spanIds,omitempty"`
	EntryCode    string   `json:"entryCode,omitempty"`
	ThreadOnly   bool     `json:"threadOnly,omitempty"`
	HasAsync     bool     `json:"hasAsync"`
	Thread       string   `json:"thread,omitempty"`
	Threads      []string `json:"threads,omitempty"`
	Start        *int64   `json:"start,omitempty"`
	Duration     *int64   `json:"duration,omitempty"`
	Code         string   `json:"code"`
	Status       string   `json:"status,omitempty"`
	State        string   `json:"state"`
	Events       []*Event `json:"events"`
	Issues       []*Event `json:"issues"`
	Integrations []*Call  `json:"integrations"`
	LogRanges    []Range  `json:"logRanges,omitempty"`
}

// Range is a run of physical lines in one source file.
type Range struct {
	Source string `json:"source"`
	Ranges []Line `json:"ranges"`
}

// Line is one run of consecutive line numbers.
type Line struct {
	Line int `json:"line"`
	Last int `json:"last"`
}

var (
	xmlReceiverRx  = regexp.MustCompile(`(?i)<(?:[\w.-]+:)?Receiver>\s*([\w.-]{1,96})\s*<`)
	xmlStatusRx    = regexp.MustCompile(`(?i)<(?:[\w.-]+:)?StatusCode>\s*(-?\d{1,12})\s*<`)
	xmlStatusMsgRx = regexp.MustCompile(`(?i)<(?:[\w.-]+:)?(?:StatusDesc|StatusMessage)>([^<]{1,512})<`)
	envelopeRx     = regexp.MustCompile(`(?i)^\s*(?:<\?xml[^>]*>\s*)?<(?:[\w.-]+:)?Envelope\b`)
	numericRx      = regexp.MustCompile(`^-?\d{1,12}$`)
	codeCleanRx    = regexp.MustCompile(`(?i)R[qs]$`)
)

// fillMessageDetails reads the receiver, status and description a message body
// states. The business log stays authoritative for everything it already says.
func fillMessageDetails(e *Event) {
	if e.Payload == nil || e.Payload.Raw == "" || (e.Kind != "request" && e.Kind != "response") {
		return
	}
	raw := e.Payload.Raw
	var receiver, status, description string
	if e.Payload.Format == "XML" {
		receiver = firstSub(xmlReceiverRx, raw)
		status = firstSub(xmlStatusRx, raw)
		description = firstSub(xmlStatusMsgRx, raw)
	} else {
		var data map[string]any
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return
		}
		root := map[string]any(data)
		for _, name := range []string{"Response", "Request"} {
			if inner, ok := data[name].(map[string]any); ok {
				root = inner
				break
			}
		}
		header := root
		for _, name := range []string{"Header", "header"} {
			if inner, ok := root[name].(map[string]any); ok {
				header = inner
				break
			}
		}
		for _, name := range []string{"Receiver", "receiver", "receiverCode"} {
			if v, ok := header[name].(string); ok {
				receiver = v
				break
			}
		}
		result := root
		if inner, ok := root[e.Code].(map[string]any); ok {
			result = inner
		} else if inner, ok := root["Status"].(map[string]any); ok {
			result = inner
		}
		for _, name := range []string{"StatusCode", "statusCode"} {
			if v, ok := result[name]; ok {
				status = scalar(v)
				break
			}
		}
		for _, name := range []string{"StatusDesc", "statusMessage", "message", "description"} {
			if v, ok := result[name].(string); ok {
				description = v
				break
			}
		}
	}
	if e.Receiver == "" && uidShapeRx.MatchString(receiver) {
		e.Receiver = receiver
		e.ReceiverLink = e.Payload.Linked
	}
	if e.Kind != "response" || !numericRx.MatchString(status) {
		return
	}
	if e.Status == "" {
		e.Status = status
	}
	if e.Status == status && strings.TrimSpace(description) != "" &&
		!strings.EqualFold(strings.TrimSpace(description), "null") && !strings.EqualFold(strings.TrimSpace(description), "undefined") {
		if e.StatusMessage == "" {
			e.StatusMessage = strings.TrimSpace(description)
		}
	}
}

func scalar(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	}
	return ""
}

func eventField(e *Event, name string) string {
	if name == "sender" {
		return e.Sender
	}
	return e.Receiver
}

func setEventField(e *Event, name, value string) {
	if name == "sender" {
		e.Sender, e.SenderLink = value, true
		return
	}
	e.Receiver, e.ReceiverLink = value, true
}

func bodyKey(e *Event) string  { return e.Source + "\x00" + e.Thread + "\x00" + e.Request }
func groupKey(e *Event) string { return bodyKey(e) + "\x00" + e.Code }

// GroupEvents builds the flows a reader sees from the events a parser reported.
func GroupEvents(events []*Event) []*Flow {
	bodies := map[string][]*Event{}
	observations := map[string][]*Event{}
	var ordinary []*Event
	for _, e := range events {
		switch e.Kind {
		case "payload-observation":
			bodies[bodyKey(e)] = append(bodies[bodyKey(e)], e)
			continue
		case "sender-observation", "receiver-observation":
			if e.Source == "" || e.Thread == "" || e.Request == "" || e.Code == "" || (e.Sender == "" && e.Receiver == "") || e.Time == nil {
				continue
			}
			observations[groupKey(e)] = append(observations[groupKey(e)], e)
			continue
		}
		ordinary = append(ordinary, e)
	}
	// Require a unique match in both directions. A repeated Request UID can
	// otherwise put the same body on two different calls.
	targets := map[*Event]*Event{}
	eligible := func(e *Event) bool {
		return e.Source != "" && e.Thread != "" && e.Request != "" && e.Code != "" && e.Time != nil &&
			(e.Kind == "request" || e.Kind == "response")
	}
	sameContext := func(a, b *Event) bool {
		return (a.TraceID == "" || b.TraceID == "" || a.TraceID == b.TraceID) &&
			(a.SpanID == "" || b.SpanID == "" || a.SpanID == b.SpanID)
	}
	compatible := func(o, e *Event) bool {
		return sameContext(o, e) && o.Time != nil && e.Time != nil && absDiff(*o.Time, *e.Time) <= 10000 &&
			(o.Async == "" || e.Async == "" || o.Async == e.Async) &&
			(o.Code == "" || o.Code == e.Code) &&
			(o.Direction == "" || o.Direction == e.Kind)
	}
	for _, e := range ordinary {
		if !eligible(e) {
			continue
		}
		for _, b := range bodies[bodyKey(e)] {
			if !compatible(b, e) {
				continue
			}
			if _, seen := targets[b]; seen {
				targets[b] = nil
			} else {
				targets[b] = e
			}
		}
	}
	out := make([]*Event, 0, len(ordinary))
	for _, e := range ordinary {
		if !eligible(e) {
			out = append(out, e)
			continue
		}
		copied := *e
		result := &copied
		if result.Payload == nil {
			var candidates []*Event
			for _, o := range bodies[bodyKey(e)] {
				if targets[o] == e {
					candidates = append(candidates, o)
				}
			}
			// Some connectors log both a SOAP envelope and its unwrapped body.
			var envelopes []*Event
			for _, o := range candidates {
				if o.Payload != nil && envelopeRx.MatchString(o.Payload.Raw) {
					envelopes = append(envelopes, o)
				}
			}
			choices := candidates
			if len(envelopes) > 0 {
				choices = envelopes
			}
			if len(choices) > 0 {
				same := true
				for _, o := range choices {
					if o.Payload.Raw != choices[0].Payload.Raw {
						same = false
						break
					}
				}
				if same {
					payload := *choices[0].Payload
					payload.Linked = true
					result.Payload = &payload
				}
			}
		}
		for _, name := range []string{"sender", "receiver"} {
			if eventField(result, name) != "" {
				continue
			}
			values := map[string]bool{}
			for _, o := range observations[groupKey(e)] {
				if !sameContext(o, e) || o.Time == nil || e.Time == nil || absDiff(*o.Time, *e.Time) > 10000 {
					continue
				}
				if v := eventField(o, name); v != "" {
					values[v] = true
				}
			}
			if len(values) == 1 {
				for v := range values {
					setEventField(result, name, v)
				}
			}
		}
		out = append(out, result)
	}
	// JBoss reuses both identifiers and workers. Resolve aliases independently
	// on each thread so a request-only event cannot borrow another thread's id.
	threads := map[string][]*Event{}
	var order []string
	for _, e := range out {
		if _, ok := threads[e.Thread]; !ok {
			order = append(order, e.Thread)
		}
		threads[e.Thread] = append(threads[e.Thread], e)
	}
	var flows []*Flow
	for _, thread := range order {
		items := threads[thread]
		// Workers can interleave several traces with the same identifiers. Only
		// borrow a partition for an untagged event when its id has one trace.
		owners := map[string]string{}
		ambiguous := map[string]bool{}
		for _, e := range items {
			if e.TraceID == "" {
				continue
			}
			for _, id := range []string{e.Request, e.Async} {
				if id == "" {
					continue
				}
				if previous, ok := owners[id]; ok && previous != e.TraceID {
					ambiguous[id] = true
				}
				owners[id] = e.TraceID
			}
		}
		partitions := map[string][]*Event{}
		var partitionOrder []string
		for _, e := range items {
			trace := e.TraceID
			if trace == "" && !ambiguous[e.Request] {
				trace = owners[e.Request]
			}
			if trace == "" && !ambiguous[e.Async] {
				trace = owners[e.Async]
			}
			if _, ok := partitions[trace]; !ok {
				partitionOrder = append(partitionOrder, trace)
			}
			partitions[trace] = append(partitions[trace], e)
		}
		for _, trace := range partitionOrder {
			flows = append(flows, groupThread(partitions[trace])...)
		}
	}
	sort.SliceStable(flows, func(i, j int) bool { return flowStart(flows[i]) > flowStart(flows[j]) })
	return flows
}

func flowStart(f *Flow) int64 {
	if f.Start == nil {
		return 0
	}
	return *f.Start
}

func absDiff(a, b int64) int64 {
	if a > b {
		return a - b
	}
	return b - a
}

func supplemental(e *Event) bool {
	return e.Kind == "config" || e.Kind == "decision" || e.Kind == "payload"
}

// threadInvocations walks one worker in record order, before sorting, because
// workers and identifiers are reused.
func threadInvocations(events []*Event) map[*Event]*invocation {
	active := map[string]*invocation{}
	owners := map[*Event]*invocation{}
	for _, e := range events {
		if e.Thread == "" {
			continue
		}
		inbound := e.Caller == "Client" || e.Caller == "MCC"
		scope := active[e.Source]
		if e.Kind == "request" && (inbound || scope == nil) {
			scope = &invocation{first: e, async: e.Async, requests: map[string]bool{}}
			active[e.Source] = scope
		}
		if scope == nil {
			continue
		}
		closing := e.Kind == "response" && (inbound || scope.first.Caller == "Gateway")
		if scope.async != "" && e.Async != "" && scope.async != e.Async {
			continue
		}
		if closing && e.Request != "" && scope.first.Request != "" && e.Request != scope.first.Request {
			continue
		}
		if closing {
			delete(active, e.Source)
		}
		if e.Kind == "request" || e.Kind == "response" {
			if scope.async == "" {
				scope.async = e.Async
			}
			if e.Request != "" {
				scope.requests[e.Request] = true
			}
		}
		owners[e] = scope
	}
	return owners
}

type invocation struct {
	first    *Event
	async    string
	requests map[string]bool
}

func groupThread(events []*Event) []*Flow {
	known := map[string]bool{}
	links := map[string]string{}
	linked := map[string]bool{}
	for _, e := range events {
		if supplemental(e) || e.Async == "" {
			continue
		}
		known[e.Async] = true
		if e.Request == "" {
			continue
		}
		// A reused Request UID is not evidence for joining two Async UIDs.
		if previous, ok := links[e.Request]; ok && previous != e.Async {
			links[e.Request] = ""
			linked[e.Request] = true
		} else {
			links[e.Request] = e.Async
		}
	}
	plain := map[string]bool{}
	for _, e := range events {
		if !supplemental(e) && e.Request != "" && e.Async == "" {
			plain[e.Request] = true
		}
	}
	owners := threadInvocations(events)
	type group struct {
		key   string
		items []*Event
	}
	groups := map[string][]*Event{}
	var order []string
	for _, e := range events {
		scope := owners[e]
		local := scope != nil && (e.Request == "" || scope.requests[e.Request])
		alias := ""
		if known[e.Request] {
			alias = e.Request
		} else {
			alias = links[e.Request]
		}
		isLinked := false
		if e.Async != "" {
			isLinked = known[e.Async]
		} else if _, ok := links[e.Request]; ok {
			isLinked = links[e.Request] != ""
		} else {
			isLinked = plain[e.Request]
		}
		if e.TraceID == "" && supplemental(e) && !isLinked && !(local && e.Async == "") {
			continue
		}
		// Never manufacture identifiers. A scope keeps id-less invocations
		// apart even when two files share timestamps and workers.
		key := e.Async
		if key == "" && local {
			if scope.async != "" {
				key = scope.async
			} else if scope.first.Request != "" {
				key = scope.first.Request
			} else if scope.first.TraceID != "" {
				key = scope.first.TraceID
			} else {
				key = "scope:" + strconv.Itoa(int(scope.first.Line)) + "\x00" + scope.first.Source
			}
		}
		if key == "" {
			key = alias
		}
		if key == "" {
			key = e.Request
		}
		if key == "" {
			key = e.TraceID
		}
		if key == "" {
			key = e.Thread
		}
		if key == "" {
			continue
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], e)
	}
	var flows []*Flow
	for _, key := range order {
		items := groups[key]
		id := key
		ordered := mergeCopies(items)
		sort.SliceStable(ordered, func(i, j int) bool { return eventTime(ordered[i]) < eventTime(ordered[j]) })
		// Each new inbound invocation starts its own flow, even when the
		// previous request never logged a response.
		start := 0
		seenInbound := false
		for i, e := range ordered {
			if e.Caller != "Client" && e.Caller != "MCC" {
				continue
			}
			if e.Kind == "request" && seenInbound {
				flows = append(flows, summarize(id, ordered[start:i], false))
				start = i
			}
			if e.Kind == "request" || e.Kind == "response" {
				seenInbound = true
			}
		}
		flows = append(flows, summarize(id, ordered[start:], false))
	}
	return flows
}

func eventTime(e *Event) int64 {
	if e.Time == nil {
		return 1 << 62
	}
	return *e.Time
}

// mergeCopies folds the same record read from two files into one event that
// keeps both physical references.
func mergeCopies(items []*Event) []*Event {
	seen := map[string][]*Event{}
	var unique []*Event
	for _, item := range items {
		ref := Ref{Source: item.Source, Line: item.Line, RouteLine: item.RouteLine, URLLine: item.URLLine, RequestLine: item.RequestLine}
		if item.Payload != nil {
			ref.PayloadLine = item.Payload.Line
		}
		event := *item
		event.Source, event.Line = "", 0
		event.RouteLine, event.URLLine, event.RequestLine = 0, 0, 0
		event.Refs = nil
		payload := item.Payload
		event.Payload = nil
		key := eventKey(&event)
		if item.RouteLine != 0 {
			event.RouteLine = item.RouteLine
		}
		copies := seen[key]
		var existing *Event
		for _, other := range copies {
			has := false
			for _, r := range other.Refs {
				if r.Source == item.Source {
					has = true
				}
			}
			if !has {
				existing = other
				break
			}
		}
		if payload != nil && (existing == nil || existing.Payload == nil) {
			target := &event
			if existing != nil && item.Time != nil {
				target = existing
			}
			copied := *payload
			copied.Source = item.Source
			target.Payload = &copied
		}
		if existing != nil && item.Time != nil {
			existing.Refs = append(existing.Refs, ref)
		} else {
			event.Refs = []Ref{ref}
			copies = append(copies, &event)
			seen[key] = copies
			unique = append(unique, &event)
		}
	}
	return unique
}

func eventKey(e *Event) string {
	b, _ := json.Marshal(e)
	return string(b)
}

// summarize turns the events of one invocation into a flow: its calls, its
// issues and the state a reader can filter on.
func summarize(id string, events []*Event, traceView bool) *Flow {
	hasAsync := false
	for _, e := range events {
		if e.Async == id && !supplemental(e) {
			hasAsync = true
			break
		}
	}
	calls := map[string]*Call{}
	var callOrder []string
	openCalls := map[string][]pendingCall{}
	requestSpans := map[string]map[string]bool{}
	if traceView {
		for _, e := range events {
			if e.Kind != "request" || e.Request == "" || e.SpanID == "" {
				continue
			}
			if requestSpans[e.Request] == nil {
				requestSpans[e.Request] = map[string]bool{}
			}
			requestSpans[e.Request][e.SpanID] = true
		}
	}
	var issues []*Event
	for i, event := range events {
		if supplemental(event) {
			continue
		}
		if event.Kind == "exception" {
			issues = append(issues, event)
			continue
		}
		fillMessageDetails(event)
		// Preserve id pairing when a response is logged in a different span.
		key := event.Request
		if key == "" {
			key = "event:" + strconv.Itoa(i)
		}
		if len(requestSpans[event.Request]) > 1 {
			key = event.SpanID + "\x00" + event.Request
		}
		// If either side lacks a Request UID, match only the same operation and
		// route on this worker (or the same span in the cross-thread view).
		thread := event.Thread
		if traceView {
			thread = event.SpanID
		}
		identity := thread + "\x00" + event.Caller + "\x00" + event.Service + "\x00" + codeCleanRx.ReplaceAllString(event.Code, "")
		pending := openCalls[identity]
		if event.Kind == "request" {
			pending = append(pending, pendingCall{key: key, request: event.Request})
			openCalls[identity] = pending
		} else {
			index := -1
			for j := len(pending) - 1; j >= 0; j-- {
				if pending[j].key == key {
					index = j
					break
				}
			}
			if index < 0 {
				for j := len(pending) - 1; j >= 0; j-- {
					if event.Request == "" || pending[j].request == "" {
						index = j
						break
					}
				}
			}
			if index >= 0 {
				key = pending[index].key
				pending = append(pending[:index], pending[index+1:]...)
				openCalls[identity] = pending
			}
		}
		call, ok := calls[key]
		if !ok {
			call = &Call{Request: event.Request}
			calls[key] = call
			callOrder = append(callOrder, key)
		}
		if event.Request != "" && call.Request == "" {
			call.Request = event.Request
		}
		call.Messages = append(call.Messages, event)
		if event.Kind == "response" && event.Status != "" && event.Status != "200" {
			issues = append(issues, event)
		}
	}
	integrations := make([]*Call, 0, len(callOrder))
	for _, key := range callOrder {
		integrations = append(integrations, calls[key])
	}
	for _, call := range integrations {
		first := call.Messages[0]
		var outbound, inbound, request, response *Event
		for _, m := range call.Messages {
			if m.Caller == "Gateway" && outbound == nil {
				outbound = m
			}
			if m.Caller == "MCC" && inbound == nil {
				inbound = m
			}
			if m.Kind == "request" && request == nil {
				request = m
			}
			if m.Kind == "response" {
				response = m
			}
		}
		switch {
		case outbound != nil:
			call.Caller = outbound.Caller
		case inbound != nil:
			call.Caller = inbound.Caller
		default:
			call.Caller = first.Caller
		}
		if outbound != nil {
			call.Service = outbound.Service
		} else {
			call.Service = first.Service
		}
		if request != nil {
			call.Receiver = request.Receiver
			call.ClientURL = request.ClientURL
		}
		if response != nil {
			call.Status = response.Status
			call.StatusMessage = response.StatusMessage
		}
		call.Complete = request != nil && response != nil && call.Status != ""
		if request != nil && request.Time != nil && response != nil && response.Time != nil && *response.Time >= *request.Time {
			duration := *response.Time - *request.Time
			call.Duration = &duration
		}
		for _, m := range call.Messages {
			m.Caller = call.Caller
			m.Service = call.Service
		}
	}
	for _, issue := range issues {
		if issue.Service != "" {
			continue
		}
		if call, ok := calls[issue.Request]; ok {
			issue.Service = call.Service
		}
		if issue.Service == "" {
			issue.Service = "Unknown"
		}
	}
	var root *Call
	for _, call := range integrations {
		if call.Caller == "Client" || call.Caller == "MCC" {
			root = call
			break
		}
	}
	if root == nil {
		for _, call := range integrations {
			if call.Request == id {
				root = call
				break
			}
		}
	}
	if root == nil {
		for _, call := range integrations {
			if call.Service == "Gateway" {
				root = call
				break
			}
		}
	}
	if root == nil && len(integrations) > 0 {
		root = integrations[0]
	}
	var main *Event
	if root != nil {
		for _, m := range root.Messages {
			if m.Kind == "response" {
				main = m
			}
		}
		if main == nil {
			main = root.Messages[0]
		}
	}
	flow := &Flow{ID: id, HasAsync: hasAsync, Events: events, Issues: issues, Integrations: integrations}
	// The window reads these as arrays. A nil slice would cross the bridge as null.
	if flow.Events == nil {
		flow.Events = []*Event{}
	}
	if flow.Issues == nil {
		flow.Issues = []*Event{}
	}
	if flow.Integrations == nil {
		flow.Integrations = []*Call{}
	}
	if len(events) > 0 {
		flow.Thread = events[0].Thread
		flow.Start = events[0].Time
		for i := len(events) - 1; i >= 0; i-- {
			if events[i].Time != nil {
				if flow.Start != nil && *events[i].Time > *flow.Start {
					duration := *events[i].Time - *flow.Start
					flow.Duration = &duration
				}
				break
			}
		}
	}
	if flow.Duration == nil && root != nil {
		flow.Duration = root.Duration
	}
	for _, e := range events {
		if e.TraceID != "" && flow.TraceID == "" {
			flow.TraceID = e.TraceID
		}
		if e.SpanID != "" && !containsString(flow.SpanIDs, e.SpanID) {
			flow.SpanIDs = append(flow.SpanIDs, e.SpanID)
		}
		if e.Kind == "request" && e.Code != "" && flow.EntryCode == "" {
			flow.EntryCode = e.Code
		}
	}
	if !traceView && !hasAsync && len(events) > 0 && id == events[0].Thread && events[0].Request == "" {
		flow.ThreadOnly = true
	}
	if main != nil && main.Code != "" {
		flow.Code = main.Code
	} else if len(issues) > 0 {
		flow.Code = "Exception"
	} else {
		flow.Code = "Configuration"
	}
	if root != nil {
		flow.Status = root.Status
	}
	switch {
	case len(issues) > 0:
		flow.State = "error"
	case len(integrations) > 0 && allComplete(integrations):
		flow.State = "success"
	default:
		flow.State = "partial"
	}
	return flow
}

type pendingCall struct{ key, request string }

func allComplete(calls []*Call) bool {
	for _, c := range calls {
		if !c.Complete {
			return false
		}
	}
	return true
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
