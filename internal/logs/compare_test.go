package logs

import "testing"

func flowOf(events ...*Event) *Flow {
	flows := GroupEvents(events)
	if len(flows) == 0 {
		return nil
	}
	return flows[0]
}

func request(kind string, at int64, code string, edit func(*Event)) *Event {
	e := &Event{Kind: kind, Time: ptr(at), Request: "r1", Async: "a1", Caller: "Client", Service: "Gateway", Code: code, Source: "a.log", Line: int(at)}
	if edit != nil {
		edit(e)
	}
	return e
}

func TestCompareFindsChangedStatusAndMissingCall(t *testing.T) {
	base := flowOf(
		request("request", 100, "PayRq", nil),
		request("request", 110, "DebitRq", func(e *Event) { e.Request, e.Caller, e.Service = "r2", "Gateway", "Wallet" }),
		request("response", 130, "DebitRs", func(e *Event) { e.Request, e.Caller, e.Service, e.Status = "r2", "Gateway", "Wallet", "200" }),
		request("response", 140, "PayRs", func(e *Event) { e.Status = "200" }),
	)
	other := flowOf(
		request("request", 200, "PayRq", nil),
		request("response", 240, "PayRs", func(e *Event) { e.Status = "500"; e.StatusMessage = "Service unavailable" }),
	)
	same := CompareFlows(base, base, false)
	if same.Changes() != 0 {
		t.Fatalf("a flow compared with itself shows %d differences", same.Changes())
	}
	diff := CompareFlows(base, other, false)
	if diff.Changes() == 0 {
		t.Fatalf("the changed flow looks identical")
	}
	var changed, missing int
	for _, row := range diff.Calls {
		if row.Change == "Changed" {
			changed++
		}
		if row.Change == "Only A" {
			missing++
		}
	}
	if changed == 0 || missing == 0 {
		t.Fatalf("want a changed call and a missing call, got %+v", diff.Calls)
	}
}

func TestCompareCanIgnoreMeasuredTimings(t *testing.T) {
	first := flowOf(
		request("request", 100, "PayRq", nil),
		request("response", 140, "PayRs", func(e *Event) { e.Status = "200" }),
	)
	slower := flowOf(
		request("request", 100, "PayRq", nil),
		request("response", 900, "PayRs", func(e *Event) { e.Status = "200" }),
	)
	if CompareFlows(first, slower, false).Changes() == 0 {
		t.Fatalf("a slower rerun should differ when timings count")
	}
	if n := CompareFlows(first, slower, true).Changes(); n != 0 {
		t.Fatalf("values-only comparison still found %d differences", n)
	}
}

func TestCompareContextCarriesNoIdentifiers(t *testing.T) {
	flow := flowOf(
		request("request", 100, "PayRq", nil),
		request("response", 140, "PayRs", func(e *Event) { e.Status = "200" }),
	)
	text := CompareContext(flow, flow)
	if text == "" {
		t.Fatalf("no summary was produced")
	}
	for _, leak := range []string{"r1", "a1", "a.log"} {
		if containsText(text, leak) {
			t.Fatalf("the summary carries %q:\n%s", leak, text)
		}
	}
}

func containsText(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
