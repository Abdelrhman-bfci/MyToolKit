package logs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultThresholdsAreRelativeToTheBaseline(t *testing.T) {
	base := Baseline{Average: 500, P95: 1200, Slowest: 4000}
	got := DefaultThresholds(base)
	if got.Average != 1000 || got.P95 != 2400 || got.Slowest != 12000 || !got.NewCodes {
		t.Fatalf("thresholds = %+v", got)
	}
}

func TestCompareAlertsReportsEveryCrossing(t *testing.T) {
	base := Baseline{Average: 500, P95: 1200, Slowest: 4000, Codes: []string{"500"}}
	thresholds := AlertThresholds{Average: 1000, P95: 2400, Slowest: 12000, NewCodes: true}
	totals := Totals{Latency: Latency{Average: at(1500), P95: at(2500)}, Peak: at(9000)}
	flows := []*Flow{
		{ID: "f1", Status: "500"},
		{ID: "f2", Status: "504"},
		{ID: "f3", Status: "200"},
	}

	report := CompareAlerts(base, thresholds, []string{"C:\\logs\\gateway.log"}, totals, flows)
	if len(report.Alerts) != 3 {
		t.Fatalf("alerts = %+v, want average, p95 and the new code", report.Alerts)
	}
	if report.Alerts[0].Kind != "average" || report.Alerts[0].Was != 500 || report.Alerts[0].Now != 1500 {
		t.Fatalf("first alert = %+v", report.Alerts[0])
	}
	if report.Alerts[1].Kind != "p95" {
		t.Fatalf("second alert = %+v", report.Alerts[1])
	}
	if report.Alerts[2].Kind != "status" || report.Alerts[2].Code != "504" {
		t.Fatalf("third alert = %+v, want only the code the baseline never saw", report.Alerts[2])
	}
}

func TestCompareAlertsStaysQuietInsideTheLimits(t *testing.T) {
	base := Baseline{Average: 500, P95: 1200, Slowest: 4000, Codes: []string{"500"}}
	thresholds := DefaultThresholds(base)
	totals := Totals{Latency: Latency{Average: at(600), P95: at(1300)}, Peak: at(4100)}
	report := CompareAlerts(base, thresholds, []string{"gateway.log"}, totals, []*Flow{{ID: "f1", Status: "500"}})
	if len(report.Alerts) != 0 {
		t.Fatalf("alerts = %+v, want none inside the limits", report.Alerts)
	}
}

func TestAlertStoreKeepsOneBaselinePerLog(t *testing.T) {
	dir := t.TempDir()
	store := NewAlerts(dir)
	files := []string{"C:\\logs\\gateway.log"}

	if _, ok := store.Baseline(files); ok {
		t.Fatal("a fresh store should have no baseline")
	}
	base := BaselineOf(files, Totals{Latency: Latency{Average: at(12000), P95: at(20000)}, Peak: at(30000), Measured: 291}, []*Flow{{Status: "500"}})
	if err := store.SetBaseline(base); err != nil {
		t.Fatal(err)
	}
	got, ok := store.Baseline(files)
	if !ok || got.Average != 12000 || got.P95 != 20000 || got.Slowest != 30000 || got.Flows != 291 {
		t.Fatalf("baseline = %+v, ok = %v", got, ok)
	}
	if len(got.Codes) != 1 || got.Codes[0] != "500" {
		t.Fatalf("codes = %v, want the non-200 statuses", got.Codes)
	}
	if got.UpdatedAt == 0 {
		t.Fatal("a stored baseline should say when it was taken")
	}
	// A different set of files is a different log.
	if _, ok := store.Baseline([]string{"C:\\logs\\other.log"}); ok {
		t.Fatal("another log should not share the baseline")
	}
	// The file keeps numbers only.
	if data, err := os.ReadFile(filepath.Join(dir, "alert-baselines.json")); err != nil || len(data) == 0 {
		t.Fatalf("baseline file: %v", err)
	}
	if err := store.Clear(files); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Baseline(files); ok {
		t.Fatal("clear should remove the baseline")
	}
}
