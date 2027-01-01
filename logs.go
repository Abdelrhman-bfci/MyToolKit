package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mytoolkit/internal/logs"
)

// LogsView is what the window shows for one selection of log files. Payloads
// and raw lines stay here and reach the window only when it asks for them.
type LogsView struct {
	Files   []string     `json:"files"`
	Flows   []*logs.Flow `json:"flows"`
	Traces  []*logs.Flow `json:"traces"`
	Spans   []*logs.Flow `json:"spans"`
	Stats   logs.Stats   `json:"stats"`
	Metrics logs.Metrics `json:"metrics"`
	Notes   []string     `json:"notes"`
}

// logsAt is the open selection: the view for the window and the session that
// holds the payloads and the original text.
type logsAt struct {
	mu      sync.Mutex
	view    *LogsView
	session *logs.Session
	history *logs.History
	alerts  *logs.AlertStore
}

// OpenLogs asks for log files and reads them.
func (a *App) OpenLogs() (*LogsView, error) {
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open logs",
		Filters: []runtime.FileFilter{
			{DisplayName: "Logs", Pattern: "*.log;*.txt;*.json;*.out"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil || len(files) == 0 {
		return nil, err
	}
	return a.ReadLogs(files)
}

// ReadLogs reads the given files and keeps them as the open selection.
func (a *App) ReadLogs(files []string) (*LogsView, error) {
	texts := make([]string, 0, len(files))
	names := make([]string, 0, len(files))
	var notes []string
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		if info.Size() > 512<<20 {
			return nil, fmt.Errorf("%s is larger than 512 MB. Split it and open the part you need.", filepath.Base(file))
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		texts = append(texts, string(b))
		names = append(names, filepath.Base(file))
	}
	session := logs.Analyze(names, texts)
	view := &LogsView{
		Files: session.Files, Flows: session.Flows, Traces: session.Traces, Spans: session.Spans,
		Stats: session.Stats, Metrics: logs.RequestMetrics(session.Flows), Notes: notes,
	}
	if len(view.Flows) == 0 {
		view.Notes = append(view.Notes, "No request was recognized in these files. The raw text is still readable.")
	}
	a.logs.mu.Lock()
	a.logs.view, a.logs.session = view, session
	a.logs.mu.Unlock()
	if err := a.logs.history.Record(files); err != nil {
		view.Notes = append(view.Notes, "The list of recent logs was not saved: "+err.Error())
	}
	return view, nil
}

// LogRaw returns the original text of one flow, read from the file again so a
// changed file shows its current content.
func (a *App) LogRaw(index int, scope string, source string) (string, error) {
	a.logs.mu.Lock()
	session := a.logs.session
	a.logs.mu.Unlock()
	if session == nil {
		return "", errors.New("no logs are open")
	}
	flow := flowAt(session, index, scope)
	if flow == nil {
		return "", errors.New("that flow is no longer open")
	}
	var ranges []logs.Line
	for _, r := range flow.LogRanges {
		if r.Source == source {
			ranges = r.Ranges
			break
		}
	}
	if len(ranges) == 0 {
		return "", errors.New("no source lines were recorded for this flow")
	}
	log := session.Logs[source]
	if log == nil {
		return "", errors.New("that file is no longer open")
	}
	// Read the file as it is now, not as it was when it was indexed.
	fresh, err := os.ReadFile(source)
	if err != nil {
		return session.ReadLines(source, ranges), nil
	}
	lines := splitText(string(fresh))
	var b []byte
	for _, r := range ranges {
		for n := r.Line; n <= r.Last && n >= 1 && n <= len(lines); n++ {
			b = append(b, lines[n-1]...)
			b = append(b, '\n')
		}
	}
	return string(b), nil
}

// LogCompare aligns two flows and reports what changed between them.
func (a *App) LogCompare(first, second int, scope string, valuesOnly bool) (*logs.Comparison, error) {
	a.logs.mu.Lock()
	session := a.logs.session
	a.logs.mu.Unlock()
	if session == nil {
		return nil, errors.New("no logs are open")
	}
	left, right := flowAt(session, first, scope), flowAt(session, second, scope)
	if left == nil || right == nil {
		return nil, errors.New("one of those flows is no longer open")
	}
	return logs.CompareFlows(left, right, valuesOnly), nil
}

// LogSummary describes one flow for a question. It carries no identifiers,
// values or file names, and the window shows it before anything is sent.
func (a *App) LogSummary(index int, scope string) (string, error) {
	a.logs.mu.Lock()
	session := a.logs.session
	a.logs.mu.Unlock()
	if session == nil {
		return "", errors.New("no logs are open")
	}
	flow := flowAt(session, index, scope)
	if flow == nil {
		return "", errors.New("that flow is no longer open")
	}
	return logs.FlowSummary(flow), nil
}

// AskLog asks Cursor about one flow. The answer is written as it arrives, the
// same way the SQL assistant writes, and nothing is kept after the app closes.
func (a *App) AskLog(chat, text, summary string) (*Answer, error) {
	return a.AskAI(Question{Chat: chat, Text: text, Summary: summary, Kind: "log"})
}

// LogSteps follows the classes that handled one request, in the order the log
// recorded them, with the values each one carried.
func (a *App) LogSteps(index int, scope, source string) ([]logs.TraceStep, error) {
	a.logs.mu.Lock()
	session := a.logs.session
	a.logs.mu.Unlock()
	if session == nil {
		return nil, errors.New("no logs are open")
	}
	flow := flowAt(session, index, scope)
	if flow == nil {
		return nil, errors.New("that flow is no longer open")
	}
	var ranges []logs.Line
	for _, r := range flow.LogRanges {
		if source == "" || r.Source == source {
			ranges, source = r.Ranges, r.Source
			break
		}
	}
	if len(ranges) == 0 {
		return nil, errors.New("no source lines were recorded for this flow")
	}
	text := session.ReadLines(source, ranges)
	if fresh, err := os.ReadFile(source); err == nil {
		lines := splitText(string(fresh))
		var b []byte
		for _, r := range ranges {
			for n := r.Line; n <= r.Last && n >= 1 && n <= len(lines); n++ {
				b = append(b, lines[n-1]...)
				b = append(b, '\n')
			}
		}
		text = string(b)
	}
	return logs.BuildClassTrace(flow, source, logs.SourceLineNumbers(ranges), text), nil
}

// FormatLogXML indents the XML documents inside a block of log text.
func (a *App) FormatLogXML(text string) string { return logs.FormatLogXML(text) }

// FormatXML indents one complete document.
func (a *App) FormatXML(text string) (string, error) { return logs.PrettyXML(text) }

// FormatJSON indents a JSON body without changing what it says.
func (a *App) FormatJSON(text string) (string, error) { return logs.PrettyJSON(text) }

// LogPayload returns one body by the id its flow carries.
func (a *App) LogPayload(id int) (string, error) {
	a.logs.mu.Lock()
	session := a.logs.session
	a.logs.mu.Unlock()
	if session == nil {
		return "", errors.New("no logs are open")
	}
	if raw, ok := session.Payload(id); ok {
		return raw, nil
	}
	return "", errors.New("that body is no longer open")
}

// LogIssues groups every issue in the open logs by type, across all flows.
func (a *App) LogIssues(scope string) (*logs.IssueReport, error) {
	a.logs.mu.Lock()
	session := a.logs.session
	a.logs.mu.Unlock()
	if session == nil {
		return nil, errors.New("no logs are open")
	}
	return logs.CollectIssues(flowsFor(session, scope)), nil
}

// LogSearchBodies finds a term inside the request and response bodies of every
// flow, so a value that never appears in a flow field can still be found.
func (a *App) LogSearchBodies(query, scope string) ([]logs.BodyMatch, error) {
	a.logs.mu.Lock()
	session := a.logs.session
	a.logs.mu.Unlock()
	if session == nil {
		return nil, errors.New("no logs are open")
	}
	return logs.SearchBodies(flowsFor(session, scope), session.Bodies, query), nil
}

// LogAlerts compares the open logs with the baseline stored for them. The first
// time a log is opened there is nothing to compare, so the numbers it shows now
// become its baseline.
func (a *App) LogAlerts() (*logs.AlertReport, error) {
	a.logs.mu.Lock()
	session, view, store := a.logs.session, a.logs.view, a.logs.alerts
	a.logs.mu.Unlock()
	if session == nil || view == nil {
		return nil, errors.New("no logs are open")
	}
	if store == nil {
		return nil, errors.New("alerts are not set up")
	}
	totals := view.Metrics.Totals
	base, ok := store.Baseline(session.Files)
	if !ok {
		base = logs.BaselineOf(session.Files, totals, session.Flows)
		if err := store.SetBaseline(base); err != nil {
			return nil, err
		}
		report := logs.CompareAlerts(base, logs.DefaultThresholds(base), session.Files, totals, session.Flows)
		report.First = true
		return &report, nil
	}
	returnPtr := logs.CompareAlerts(base, logs.DefaultThresholds(base), session.Files, totals, session.Flows)
	return &returnPtr, nil
}

// LogAcceptBaseline stores what the open logs show now as the new baseline.
func (a *App) LogAcceptBaseline() (*logs.AlertReport, error) {
	a.logs.mu.Lock()
	session, view, store := a.logs.session, a.logs.view, a.logs.alerts
	a.logs.mu.Unlock()
	if session == nil || view == nil {
		return nil, errors.New("no logs are open")
	}
	if store == nil {
		return nil, errors.New("alerts are not set up")
	}
	base := logs.BaselineOf(session.Files, view.Metrics.Totals, session.Flows)
	if err := store.SetBaseline(base); err != nil {
		return nil, err
	}
	report := logs.CompareAlerts(base, logs.DefaultThresholds(base), session.Files, view.Metrics.Totals, session.Flows)
	report.First = true
	return &report, nil
}

// LogResetAlerts forgets the stored baseline for the open logs.
func (a *App) LogResetAlerts() error {
	a.logs.mu.Lock()
	session, store := a.logs.session, a.logs.alerts
	a.logs.mu.Unlock()
	if session == nil {
		return errors.New("no logs are open")
	}
	if store == nil {
		return errors.New("alerts are not set up")
	}
	return store.Clear(session.Files)
}

// flowsFor picks the flow list a scope reads.
func flowsFor(session *logs.Session, scope string) []*logs.Flow {
	switch scope {
	case "trace":
		return session.Traces
	case "span":
		return session.Spans
	}
	return session.Flows
}

func flowAt(session *logs.Session, index int, scope string) *logs.Flow {
	list := flowsFor(session, scope)
	if index < 0 || index >= len(list) {
		return nil
	}
	return list[index]
}

// splitText gives the physical lines of a file, accepting mixed line endings.
func splitText(text string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			lines = append(lines, trimCR(text[start:i]))
			start = i + 1
		} else if text[i] == '\r' && (i+1 >= len(text) || text[i+1] != '\n') {
			lines = append(lines, text[start:i])
			start = i + 1
		}
	}
	if start < len(text) {
		lines = append(lines, trimCR(text[start:]))
	}
	return lines
}

func trimCR(s string) string {
	if n := len(s); n > 0 && s[n-1] == '\r' {
		return s[:n-1]
	}
	return s
}

// LogHistory is the recent list together with the startup preference.
type LogHistory struct {
	Entries []logs.Recent `json:"entries"`
	Restore bool          `json:"restore"`
}

// LogHistory gives the recent selections and whether the newest one reopens at startup.
func (a *App) LogHistory() LogHistory {
	entries := a.logs.history.List()
	if entries == nil {
		entries = []logs.Recent{}
	}
	return LogHistory{Entries: entries, Restore: a.logs.history.Restore()}
}

// RestoreOnStartup keeps the preference for reopening the newest selection.
func (a *App) RestoreOnStartup(on bool) (LogHistory, error) {
	if err := a.logs.history.SetRestore(on); err != nil {
		return a.LogHistory(), err
	}
	return a.LogHistory(), nil
}

// restoreLogs reopens the newest selection when the preference is on. A file
// that is gone is reported in the notes and never blocks the window.
func (a *App) restoreLogs() {
	if !a.logs.history.Restore() {
		return
	}
	entries := a.logs.history.List()
	if len(entries) == 0 {
		return
	}
	_, _ = a.ReadLogs(entries[0].Files)
}

// RecentLogs lists the selections opened before, newest first.
func (a *App) RecentLogs() []logs.Recent { return a.logs.history.List() }

// OpenRecentLog reads a selection from the history again.
func (a *App) OpenRecentLog(id string) (*LogsView, error) {
	files, ok := a.logs.history.Find(id)
	if !ok {
		return nil, errors.New("that entry is no longer in the history")
	}
	for _, file := range files {
		if _, err := os.Stat(file); err != nil {
			return nil, fmt.Errorf("%s has moved. Open the logs again to select it.", filepath.Base(file))
		}
	}
	return a.ReadLogs(files)
}

// RemoveRecentLog forgets one selection. The files are left as they are.
func (a *App) RemoveRecentLog(id string) error { return a.logs.history.Remove(id) }

// ClearRecentLogs forgets every selection.
func (a *App) ClearRecentLogs() error { return a.logs.history.Clear() }
