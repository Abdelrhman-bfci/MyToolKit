package logs

import (
	"os"
	"strings"
	"testing"
)

func TestBuildClassTraceFollowsOneRequest(t *testing.T) {
	text, err := os.ReadFile("testdata/gateway.log")
	if err != nil {
		t.Fatal(err)
	}
	session := Analyze([]string{"gateway.log"}, []string{string(text)})
	var payment *Flow
	for _, flow := range session.Flows {
		if flow.Code == "PaymentAddRs" {
			payment = flow
		}
	}
	if payment == nil || len(payment.LogRanges) == 0 {
		t.Fatalf("the payment flow has no lines")
	}
	ranges := payment.LogRanges[0].Ranges
	steps := BuildClassTrace(payment, payment.LogRanges[0].Source, SourceLineNumbers(ranges), session.ReadLines(payment.LogRanges[0].Source, ranges))
	if len(steps) == 0 {
		t.Fatalf("no step was read")
	}
	var inputs, outputs int
	for _, step := range steps {
		inputs += len(step.Input)
		outputs += len(step.Output)
		if step.Name == "" {
			t.Fatalf("a step has no class name: %+v", step)
		}
	}
	if inputs == 0 || outputs == 0 {
		t.Fatalf("want values on both sides, got %d in and %d out", inputs, outputs)
	}
	for _, step := range steps {
		for _, value := range step.Input {
			if strings.Contains(value.Raw, "PaymentAddRq") || strings.Contains(value.Raw, "DebitAddRq") {
				return
			}
		}
	}
	t.Fatalf("no message value was attached to a step")
}
