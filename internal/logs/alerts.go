package logs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Alerts watch a log against the numbers it showed last time. Flowline has no
// monitoring at all: a slow release only shows up when someone opens the
// dashboard and remembers what it looked like before. A baseline is stored per
// log and compared on every open.
type AlertThresholds struct {
	// Average is the mean latency in milliseconds that must not be crossed.
	Average int64 `json:"average"`
	// P95 is the 95th percentile latency in milliseconds that must not be crossed.
	P95 int64 `json:"p95"`
	// Slowest is the longest single request in milliseconds that must not be crossed.
	Slowest int64 `json:"slowest"`
	// NewCodes raises an alert when a non-200 status appears that the baseline
	// never saw.
	NewCodes bool `json:"newCodes"`
}

// DefaultThresholds are the limits a log starts with: twice the stored average,
// twice the stored P95 and three times the slowest request, and any new non-200
// code. They are relative so a log with 200 ms requests is not judged by the
// same numbers as one with 12 seconds.
func DefaultThresholds(base Baseline) AlertThresholds {
	return AlertThresholds{
		Average:  base.Average * 2,
		P95:      base.P95 * 2,
		Slowest:  base.Slowest * 3,
		NewCodes: true,
	}
}

// Baseline is what one log looked like when it was last accepted.
type Baseline struct {
	// Key names the log: its file names, so the same set is compared with itself.
	Key       string   `json:"key"`
	Files     []string `json:"files"`
	Average   int64    `json:"average"`
	P95       int64    `json:"p95"`
	Slowest   int64    `json:"slowest"`
	Flows     int      `json:"flows"`
	Codes     []string `json:"codes"`
	UpdatedAt int64    `json:"updatedAt"`
}

// Alert is one thing that crossed a threshold.
type Alert struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	// Was and Now are the two numbers being compared, in milliseconds where the
	// kind is a latency.
	Was  int64  `json:"was"`
	Now  int64  `json:"now"`
	Code string `json:"code,omitempty"`
}

// AlertReport is the comparison of one log with its stored baseline.
type AlertReport struct {
	Key        string          `json:"key"`
	Files      []string        `json:"files"`
	Baseline   *Baseline       `json:"baseline,omitempty"`
	Thresholds AlertThresholds `json:"thresholds"`
	Alerts     []Alert         `json:"alerts"`
	// First is true when this log has no baseline yet, so nothing could be
	// compared and the numbers it has now became the baseline.
	First bool `json:"first"`
}

// AlertStore keeps one baseline per log on this device. Only numbers and status
// codes are written: no payloads, no request ids.
type AlertStore struct {
	file string
	now  func() time.Time
}

type alertFile struct {
	Baselines map[string]Baseline `json:"baselines"`
}

// NewAlerts reads and writes baselines in the given folder.
func NewAlerts(dir string) *AlertStore {
	return &AlertStore{file: filepath.Join(dir, "alert-baselines.json"), now: time.Now}
}

// KeyOf names a log by its file names, so the same set is compared with itself.
func KeyOf(files []string) string {
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, filepath.Base(file))
	}
	sort.Strings(names)
	key := ""
	for _, name := range names {
		key += name + "\n"
	}
	return key
}

func (s *AlertStore) load() alertFile {
	b, err := os.ReadFile(s.file)
	if err != nil {
		return alertFile{Baselines: map[string]Baseline{}}
	}
	var data alertFile
	if json.Unmarshal(b, &data) != nil || data.Baselines == nil {
		return alertFile{Baselines: map[string]Baseline{}}
	}
	return data
}

// Baseline gives the stored baseline for a log, if there is one.
func (s *AlertStore) Baseline(files []string) (Baseline, bool) {
	base, ok := s.load().Baselines[KeyOf(files)]
	return base, ok
}

// SetBaseline replaces the stored baseline for a log.
func (s *AlertStore) SetBaseline(base Baseline) error {
	data := s.load()
	if data.Baselines == nil {
		data.Baselines = map[string]Baseline{}
	}
	base.UpdatedAt = s.now().UnixMilli()
	data.Baselines[base.Key] = base
	return s.write(data)
}

// Clear removes the baseline for a log, so the next open sets a new one.
func (s *AlertStore) Clear(files []string) error {
	data := s.load()
	delete(data.Baselines, KeyOf(files))
	return s.write(data)
}

func (s *AlertStore) write(data alertFile) error {
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.file, b, 0o644)
}

// BaselineOf reads the numbers a view shows into a baseline.
func BaselineOf(files []string, totals Totals, flows []*Flow) Baseline {
	base := Baseline{
		Key:     KeyOf(files),
		Files:   files,
		Average: ms(totals.Average),
		P95:     ms(totals.P95),
		Slowest: ms(totals.Peak),
		Flows:   totals.Measured,
		Codes:   non200Codes(flows),
	}
	return base
}

// non200Codes lists every non-200 status the flows answered with, once each.
func non200Codes(flows []*Flow) []string {
	seen := map[string]bool{}
	var codes []string
	for _, flow := range flows {
		if flow == nil || flow.Status == "" || flow.Status == "200" {
			continue
		}
		if !seen[flow.Status] {
			seen[flow.Status] = true
			codes = append(codes, flow.Status)
		}
	}
	sort.Strings(codes)
	return codes
}

// CompareAlerts judges a log against a baseline. Every crossing becomes one
// alert; nothing is reported when the numbers are inside their limits.
func CompareAlerts(base Baseline, thresholds AlertThresholds, files []string, totals Totals, flows []*Flow) AlertReport {
	report := AlertReport{
		Key:        KeyOf(files),
		Files:      files,
		Baseline:   &base,
		Thresholds: thresholds,
	}
	if thresholds.Average > 0 && ms(totals.Average) > thresholds.Average {
		report.Alerts = append(report.Alerts, Alert{
			Kind:    "average",
			Message: "Average latency is above its limit",
			Was:     base.Average,
			Now:     ms(totals.Average),
		})
	}
	if thresholds.P95 > 0 && ms(totals.P95) > thresholds.P95 {
		report.Alerts = append(report.Alerts, Alert{
			Kind:    "p95",
			Message: "P95 latency is above its limit",
			Was:     base.P95,
			Now:     ms(totals.P95),
		})
	}
	if thresholds.Slowest > 0 && ms(totals.Peak) > thresholds.Slowest {
		report.Alerts = append(report.Alerts, Alert{
			Kind:    "slowest",
			Message: "The slowest request is above its limit",
			Was:     base.Slowest,
			Now:     ms(totals.Peak),
		})
	}
	if thresholds.NewCodes {
		known := map[string]bool{}
		for _, code := range base.Codes {
			known[code] = true
		}
		for _, code := range non200Codes(flows) {
			if known[code] {
				continue
			}
			report.Alerts = append(report.Alerts, Alert{
				Kind:    "status",
				Message: "A non-200 status the baseline never saw",
				Code:    code,
			})
		}
	}
	return report
}

// ms reads a measurement that may be missing as a number.
func ms(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
