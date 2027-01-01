package logs

import (
	"os"
	"testing"
)

// The sample log is the one used to look at the screens by hand: one payment
// that fails at the switch and one that completes, both through every service
// the gateway calls, so the diagram, the timeline, the class trace and the
// comparison all have something to show.
func TestSampleLogCoversEveryService(t *testing.T) {
	text, err := os.ReadFile("testdata/services.log")
	if err != nil {
		t.Fatal(err)
	}
	session := Analyze([]string{"services.log"}, []string{string(text)})
	if len(session.Flows) != 2 {
		t.Fatalf("want two flows in the sample, got %d", len(session.Flows))
	}
	want := map[string]bool{
		"Client": false, "Gateway": false, "Fraud": false,
		"Limits": false, "Wallet (Source of Fund)": false, "Switch": false, "Notification": false,
	}
	states := map[string]int{}
	for _, flow := range session.Flows {
		states[flow.State]++
		for _, call := range flow.Integrations {
			for _, name := range []string{call.Caller, call.Service} {
				if _, ok := want[name]; ok {
					want[name] = true
				}
			}
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("%s does not appear in the sample log", name)
		}
	}
	if states["error"] != 1 || states["success"] != 1 {
		t.Fatalf("want one failing and one successful run, got %v", states)
	}
	for _, flow := range session.Flows {
		if len(flow.Integrations) < 6 {
			t.Errorf("%s: want at least six calls, got %d", flow.Code, len(flow.Integrations))
		}
		if len(flow.LogRanges) == 0 {
			t.Fatalf("%s: no source lines", flow.Code)
		}
		ranges := flow.LogRanges[0].Ranges
		steps := BuildClassTrace(flow, flow.LogRanges[0].Source, SourceLineNumbers(ranges), session.ReadLines(flow.LogRanges[0].Source, ranges))
		if len(steps) < 5 {
			t.Errorf("%s: want several class steps, got %d", flow.Code, len(steps))
		}
	}
}
