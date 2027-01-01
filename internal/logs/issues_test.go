package logs

import "testing"

func at(ms int64) *int64 { return &ms }

func TestCollectIssuesGroupsByTypeAcrossFlows(t *testing.T) {
	flows := []*Flow{
		{ID: "f1", Code: "AuthRq", Start: at(1000), Issues: []*Event{
			{Kind: "error", Code: "AuthRs", Status: "500", Service: "Switch", StatusMessage: "boom", Line: 4},
			{Kind: "error", Code: "AuthRs", Status: "500", Service: "Switch", StatusMessage: "boom again", Line: 9},
		}},
		{ID: "f2", Code: "PmtRq", Start: at(2000), Issues: []*Event{
			{Kind: "error", Code: "AuthRs", Status: "500", Service: "Switch", Line: 2},
			{Kind: "warning", Code: "Slow", Status: "200", Service: "Fraud", Line: 7},
		}},
		{ID: "f3", Code: "PmtRq", Start: at(3000)},
	}

	report := CollectIssues(flows)
	if report.Total != 4 || report.Flows != 2 || report.Scanned != 3 {
		t.Fatalf("totals = %d issues in %d of %d flows", report.Total, report.Flows, report.Scanned)
	}
	if len(report.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(report.Groups))
	}
	top := report.Groups[0]
	if top.Code != "AuthRs" || top.Status != "500" || top.Service != "Switch" {
		t.Fatalf("first group = %+v", top)
	}
	if top.Count != 3 || top.Flows != 2 {
		t.Fatalf("AuthRs count = %d in %d flows, want 3 in 2", top.Count, top.Flows)
	}
	if top.First == nil || *top.First != 1000 || top.Last == nil || *top.Last != 2000 {
		t.Fatalf("first/last = %v/%v, want 1000/2000", top.First, top.Last)
	}
	if top.Message != "boom" {
		t.Fatalf("message = %q, want the first one seen", top.Message)
	}
	// Newest hit first, so a reviewer lands on the latest occurrence.
	if len(top.Hits) != 3 || top.Hits[0].ID != "f2" || top.Hits[2].ID != "f1" {
		t.Fatalf("hits = %+v, want newest flow first", top.Hits)
	}
}

func TestCollectIssuesSplitsOnStatusAndService(t *testing.T) {
	flows := []*Flow{{ID: "f1", Issues: []*Event{
		{Kind: "error", Code: "AuthRs", Status: "500", Service: "Switch"},
		{Kind: "error", Code: "AuthRs", Status: "504", Service: "Switch"},
		{Kind: "error", Code: "AuthRs", Status: "500", Service: "Fraud"},
	}}}
	if got := len(CollectIssues(flows).Groups); got != 3 {
		t.Fatalf("groups = %d, want 3 distinct kinds", got)
	}
}

func TestCollectIssuesWithNothingWrong(t *testing.T) {
	report := CollectIssues([]*Flow{{ID: "f1", Code: "AuthRq"}})
	if report.Total != 0 || report.Flows != 0 || len(report.Groups) != 0 || report.Scanned != 1 {
		t.Fatalf("report = %+v, want an empty report over one flow", report)
	}
}
