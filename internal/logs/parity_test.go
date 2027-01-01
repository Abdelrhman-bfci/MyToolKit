package logs

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The golden file is what Flowline's own reader produces for the same log, so
// this test holds the port to the reference behaviour.
func TestMatchesFlowline(t *testing.T) {
	text, err := os.ReadFile("testdata/gateway.log")
	if err != nil {
		t.Fatal(err)
	}
	goldenBytes, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	session := Analyze([]string{"gateway.log"}, []string{string(text)})
	got := compactSession(session)
	var want any
	if err := json.Unmarshal(goldenBytes, &want); err != nil {
		t.Fatal(err)
	}
	gotBytes, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var have any
	if err := json.Unmarshal(gotBytes, &have); err != nil {
		t.Fatal(err)
	}
	want = stripNulls(want)
	have = stripNulls(have)
	if !reflect.DeepEqual(want, have) {
		t.Errorf("the port and Flowline disagree\nwant: %s\ngot:  %s", pretty(want), pretty(have))
	}
}

func compactSession(s *Session) map[string]any {
	compact := func(flows []*Flow) []any {
		out := []any{}
		for _, f := range flows {
			calls := []any{}
			for _, c := range f.Integrations {
				calls = append(calls, map[string]any{
					"request": c.Request, "caller": c.Caller, "service": c.Service, "status": c.Status,
					"complete": c.Complete, "duration": c.Duration, "messages": len(c.Messages),
				})
			}
			events := []any{}
			for _, e := range f.Events {
				var payload any
				if e.Payload != nil {
					payload = map[string]any{"format": e.Payload.Format, "line": e.Payload.Line}
				}
				event := map[string]any{
					"kind": e.Kind, "code": e.Code, "request": e.Request, "async": e.Async,
					"caller": e.Caller, "service": e.Service, "status": e.Status, "thread": e.Thread,
					"time": e.Time, "name": e.Name, "value": e.Value, "inferred": e.Inferred, "payload": payload,
				}
				if e.Line != 0 {
					event["line"] = e.Line
				}
				events = append(events, event)
			}
			out = append(out, map[string]any{
				"id": f.ID, "scope": f.Scope, "code": f.Code, "status": f.Status, "state": f.State,
				"thread": f.Thread, "hasAsync": f.HasAsync, "start": f.Start, "duration": f.Duration,
				"traceId": f.TraceID, "spanIds": f.SpanIDs, "integrations": calls, "events": events,
				"logRanges": f.LogRanges,
			})
		}
		return out
	}
	return map[string]any{
		"stats":  s.Stats,
		"flows":  compact(s.Flows),
		"traces": compact(s.Traces),
		"spans":  compact(s.Spans),
	}
}

// stripNulls drops empty values so an omitted field and a null field compare
// the same way.
func stripNulls(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, item := range t {
			if item == nil {
				continue
			}
			if s, ok := item.(string); ok && s == "" {
				continue
			}
			if b, ok := item.(bool); ok && !b {
				continue
			}
			out[k] = stripNulls(item)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = stripNulls(item)
		}
		return out
	}
	return v
}

func pretty(v any) string {
	b, _ := json.MarshalIndent(v, "", " ")
	return strings.ReplaceAll(string(b), "\n", " ")
}

var _ = fmt.Sprint
