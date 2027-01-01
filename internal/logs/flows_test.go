package logs

import (
	"testing"
)

// These cases come from Flowline's own tests, so the port keeps the behaviour
// the reader already relies on.

func msg(kind string, at int64, extra func(*Event)) *Event {
	e := &Event{Kind: kind, Time: ptr(at), Request: "r1", Async: "a1", Caller: "Client", Service: "Gateway", Code: "P001", Source: "first.log", Line: int(at)}
	if extra != nil {
		extra(e)
	}
	return e
}

func TestGroupsCompletedFlow(t *testing.T) {
	flows := GroupEvents([]*Event{msg("request", 100, nil), msg("response", 110, func(e *Event) { e.Status = "200" })})
	if len(flows) != 1 {
		t.Fatalf("want one flow, got %d", len(flows))
	}
	f := flows[0]
	if f.ID != "a1" || !f.HasAsync || f.Code != "P001" || f.State != "success" || f.Duration == nil || *f.Duration != 10 || len(f.Integrations) != 1 {
		t.Fatalf("unexpected flow: %+v", f)
	}
}

func TestIncludesInternalComponents(t *testing.T) {
	flows := GroupEvents([]*Event{
		msg("request", 100, nil),
		msg("request", 102, func(e *Event) { e.Request, e.Caller, e.Service = "r2", "Gateway", "Switch" }),
		msg("response", 108, func(e *Event) { e.Request, e.Caller, e.Service, e.Status = "r2", "Gateway", "Switch", "200" }),
		msg("response", 110, func(e *Event) { e.Status = "200" }),
	})
	if len(flows[0].Integrations) != 2 || flows[0].State != "success" {
		t.Fatalf("want two calls in a successful flow: %+v", flows[0])
	}
}

func TestDoesNotJoinDistinctAsyncIDs(t *testing.T) {
	flows := GroupEvents([]*Event{
		msg("request", 100, nil),
		msg("request", 101, func(e *Event) { e.Async = "a2" }),
		msg("response", 102, func(e *Event) { e.Async, e.Status = "", "200" }),
	})
	seen := map[string]bool{}
	for _, f := range flows {
		seen[f.ID] = true
	}
	for _, want := range []string{"a1", "a2", "r1"} {
		if !seen[want] {
			t.Errorf("missing flow %q in %v", want, seen)
		}
	}
}

func TestMergesCrossFileCopies(t *testing.T) {
	request := msg("request", 100, nil)
	copy := msg("request", 100, func(e *Event) { e.Source, e.Line = "second.log", 7 })
	flows := GroupEvents([]*Event{request, copy, msg("response", 110, func(e *Event) { e.Status = "500" })})
	if len(flows[0].Events) != 2 || len(flows[0].Events[0].Refs) != 2 || flows[0].State != "error" {
		t.Fatalf("copies not merged: %+v", flows[0])
	}
}

func TestKeepsOnlyUnambiguousConfiguration(t *testing.T) {
	flows := GroupEvents([]*Event{
		msg("request", 100, nil),
		msg("response", 110, func(e *Event) { e.Status = "200" }),
		{Kind: "config", Time: ptr(int64(105)), Async: "a1", Name: "Enable Promo", Value: "false", Source: "synthetic", Line: 3},
	})
	if len(flows[0].Integrations) != 1 {
		t.Fatalf("configuration became a call")
	}
	count := 0
	for _, e := range flows[0].Events {
		if e.Kind == "config" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("want the configuration kept once, got %d", count)
	}
	ambiguous := GroupEvents([]*Event{
		msg("request", 100, nil),
		msg("request", 101, func(e *Event) { e.Async = "a2" }),
		{Kind: "config", Request: "r1", Time: ptr(int64(102)), Name: "Flag", Value: "true"},
	})
	total := 0
	for _, f := range ambiguous {
		for _, e := range f.Events {
			if e.Kind == "config" {
				total++
			}
		}
	}
	if total != 0 {
		t.Fatalf("ambiguous configuration was linked: %d", total)
	}
}

func collect(texts ...string) ([]*Event, *Stats) {
	events := []*Event{}
	stats := &Stats{}
	p := NewParser(func(e *Event) { events = append(events, e) }, stats)
	line := 0
	for _, text := range texts {
		line++
		p.Consume(text, line)
	}
	p.Finish()
	return events, stats
}

const jbossHeader = "[12/17/26 13:12:40:438 GMT+02:00] default task-16 Service FINE  "

func configs(events []*Event) [][2]string {
	var out [][2]string
	for _, e := range events {
		if e.Kind == "config" {
			out = append(out, [2]string{e.Name, e.Value})
		}
	}
	return out
}

func TestExtractsScalarConfigurationWithIDs(t *testing.T) {
	events, stats := collect(
		jbossHeader+"Async UID: a1 configuration Enable Promo: false, Retry Limit: 3",
		jbossHeader+"configuration Feature X: true",
		jbossHeader+"Async UID: a1 configuration Password: 1234",
	)
	got := configs(events)
	want := [][2]string{{"Enable Promo", "false"}, {"Retry Limit", "3"}}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("want %v, got %v", want, got)
		}
	}
	if stats.UnlinkedConfig != 1 {
		t.Fatalf("want one unlinked setting, got %d", stats.UnlinkedConfig)
	}
}

func TestExtractsTextAndDecimalConfiguration(t *testing.T) {
	events, stats := collect(
		jbossHeader+"Async UID: a1 configuration Mode: strict, Threshold: 2.75, Label: \"canary group\", Endpoint: https://example.test",
		jbossHeader+"configuration Orphan: staging",
		jbossHeader+"Async UID: a1 configuration Password: abc",
	)
	got := configs(events)
	want := [][2]string{{"Mode", "strict"}, {"Threshold", "2.75"}, {"Label", "\"canary group\""}}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("want %v, got %v", want, got)
		}
	}
	if stats.UnlinkedConfig != 1 {
		t.Fatalf("want one unlinked setting, got %d", stats.UnlinkedConfig)
	}
}

func TestInfersSameThreadConfigurationWhileActive(t *testing.T) {
	h := func(clock string, thread string) string {
		return "[12/17/26 " + clock + " GMT+02:00] default " + thread + " Service FINE : "
	}
	events, stats := collect(
		h("13:12:40:000", "task-16"),
		"Message received by Gateway:",
		"Request Message Business Info: Msg Code: PmtAddRq, Request UID: r1",
		h("13:12:41:000", "task-16"),
		"configuration Enable Promo: false",
		h("13:12:42:000", "task-17"),
		"configuration Other: true",
		h("13:13:42:000", "task-16"),
		"configuration Expired: true",
		h("13:13:43:000", "task-16"),
		"Message sent by Gateway:",
		"Response Message Business Info: Msg Code: PmtAddRs, Request UID: r1, Status code: 200",
		h("13:13:44:000", "task-16"),
		"configuration After: true",
	)
	var got [][3]string
	for _, e := range events {
		if e.Kind == "config" {
			got = append(got, [3]string{e.Name, e.Value, e.Request})
		}
	}
	if len(got) != 1 || got[0] != [3]string{"Enable Promo", "false", "r1"} {
		t.Fatalf("want the active request's setting only, got %v", got)
	}
	if stats.UnlinkedConfig != 3 {
		t.Fatalf("want three unlinked settings, got %d", stats.UnlinkedConfig)
	}
}

func TestPreservesLoggedPeers(t *testing.T) {
	peers := []string{"Wallet", "SOF", "Fraud Engine", "WalletWebServiceClientConnector", "Fraud.Engine_Client", "WalletFraud"}
	var texts []string
	for i, peer := range peers {
		texts = append(texts,
			"[12/17/26 13:12:40:000 GMT+02:00] default task-16 Service FINE : ",
			"Message sent to "+peer+":",
			"Request Message Business Info: Msg Code: CheckRq, Request UID: r"+itoa(i)+", Async UID: root",
		)
	}
	events, _ := collect(texts...)
	var services []string
	for _, e := range events {
		if e.Kind == "request" {
			services = append(services, e.Service)
		}
	}
	want := []string{"Wallet (Source of Fund)", "SOF", "Fraud Engine", "WalletWebServiceClientConnector (Source of Fund)", "Fraud.Engine_Client", "WalletFraud"}
	if len(services) != len(want) {
		t.Fatalf("want %v, got %v", want, services)
	}
	for i := range want {
		if services[i] != want[i] {
			t.Fatalf("want %v, got %v", want, services)
		}
	}
}

func TestRepeatedCallsStayDistinct(t *testing.T) {
	flow := GroupEvents([]*Event{
		msg("request", 100, nil),
		msg("request", 102, func(e *Event) {
			e.Request, e.Caller, e.Service, e.Code = "r2", "Gateway", "Wallet (Source of Fund)", "DebitAddRq"
		}),
		msg("request", 104, func(e *Event) {
			e.Request, e.Caller, e.Service, e.Code = "r3", "Gateway", "Wallet (Source of Fund)", "DebitAddRq"
		}),
		msg("request", 106, func(e *Event) { e.Request, e.Caller, e.Service, e.Code = "r4", "Gateway", "Switch", "PmtAdvRq" }),
	})[0]
	want := []string{"r1", "r2", "r3", "r4"}
	if len(flow.Integrations) != len(want) {
		t.Fatalf("want %d calls, got %d", len(want), len(flow.Integrations))
	}
	for i, request := range want {
		if flow.Integrations[i].Request != request {
			t.Fatalf("call %d: want %s, got %s", i, request, flow.Integrations[i].Request)
		}
	}
}

func TestDecisionIsInferredNotACall(t *testing.T) {
	h := func(clock string) string {
		return "[12/17/26 13:12:" + clock + " GMT+02:00] default task-16  Service FINE "
	}
	events, _ := collect(
		h("40:000"),
		"Message received by Gateway:",
		"Request Message Business Info: Msg Code: PmtAddRq, Request UID: r1, Async UID: a1",
		h("40:100")+"CoreBankingService createDummyDebitResponse Will Skip DebitAddRq as enforced by Dummy Debit Rule",
		h("40:200"),
		"Message sent to Switch:",
		"Request Message Business Info: Msg Code: PmtAdvRq, Request UID: r2, Async UID: a1",
		h("41:000"),
		"Message sent by Gateway:",
		"Response Message Business Info: Msg Code: PmtAddRs, Request UID: r1, Async UID: a1, Status code: 200",
	)
	var decisions []*Event
	for _, e := range events {
		if e.Kind == "decision" {
			decisions = append(decisions, e)
		}
	}
	if len(decisions) != 1 || decisions[0].Request != "r1" || !decisions[0].Inferred || decisions[0].Line != 4 {
		t.Fatalf("unexpected decision: %+v", decisions)
	}
	flow := GroupEvents(events)[0]
	if len(flow.Integrations) != 2 {
		t.Fatalf("want two calls, got %d", len(flow.Integrations))
	}
}

func TestObservedContextSkipsPrivateFields(t *testing.T) {
	h := func(clock, thread string) string {
		return "[12/17/26 13:12:" + clock + " GMT+02:00] default " + thread + "  Service FINE : "
	}
	events, stats := collect(
		h("40:000", "task-16")+"Message received by Gateway:",
		"Request Message Business Info: Msg Code: PmtAddRq, Request UID: r1, Async UID: a1",
		h("40:100", "task-16")+"CardValidationTask bankAccountTypeCode=SDA",
		h("40:200", "task-16")+"Source Retrieve for BTC: 5859 and AccountType: SDA Bank SOF Code: CashAcceptanceSOF",
		h("40:300", "task-16")+"VelocityControlInputData -->ChannelCode: MF_MOB AccountTypeCode: SPCS BillTypeCode: null CIF: private",
		h("40:400", "task-17")+"VelocityControlInputData -->ChannelCode: OTHER",
	)
	var got [][2]string
	for _, e := range events {
		if e.Category == "Observed context" {
			got = append(got, [2]string{e.Name, e.Value})
			if !e.Inferred || e.Async != "a1" {
				t.Errorf("context should belong to the active request: %+v", e)
			}
		}
	}
	want := [][2]string{{"Bank account type code", "SDA"}, {"BTC (source retrieval)", "5859"},
		{"AccountType (source retrieval)", "SDA"}, {"Bank SOF Code", "CashAcceptanceSOF"},
		{"Channel code", "MF_MOB"}, {"AccountTypeCode (velocity)", "SPCS"}}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("want %v, got %v", want, got)
		}
	}
	if stats.UnlinkedConfig != 1 {
		t.Fatalf("want one unlinked setting, got %d", stats.UnlinkedConfig)
	}
}

func TestFraudEngineConfigurationKeepsEndpoint(t *testing.T) {
	events, _ := collect(
		jbossHeader+"Async UID: a1 execute FraudEngine Configuration : [URL=http://example.test:8712/fraud/predict, ConnectionMode=ASYNC]",
		jbossHeader+"Async UID: a1 Case BillType with AcctType BNPL configuration Enable Promo: false",
		jbossHeader+"Async UID: a1 execute FraudEngine Configuration : [URL=http://user:secret@example.test/fraud/predict?token=secret, Mode=SYNC]",
	)
	find := func(name string) *Event {
		for _, e := range events {
			if e.Name == name {
				return e
			}
		}
		return nil
	}
	mode := find("ConnectionMode")
	if mode == nil || mode.Description != "execute FraudEngine Configuration" || mode.Component != "FraudEngine" || mode.Endpoint != "http://example.test:8712/fraud/predict" {
		t.Fatalf("unexpected FraudEngine setting: %+v", mode)
	}
	promo := find("Enable Promo")
	if promo == nil || promo.Description != "Case BillType with AcctType BNPL configuration" {
		t.Fatalf("unexpected bill type setting: %+v", promo)
	}
	secret := find("Mode")
	if secret == nil || secret.Endpoint != "" {
		t.Fatalf("a URL with credentials must not become an endpoint: %+v", secret)
	}
}

func TestSenderAndReceiverObservations(t *testing.T) {
	base := &Event{Kind: "request", Time: ptr(int64(1000)), Source: "a", Thread: "t", Request: "r", Code: "PayRq", Caller: "Client", Service: "Gateway"}
	observation := func(kind, value string, at int64, source string) *Event {
		e := &Event{Kind: kind, Time: ptr(at), Source: source, Thread: "t", Request: "r", Code: "PayRq"}
		if kind == "sender-observation" {
			e.Sender = value
		} else {
			e.Receiver = value
		}
		return e
	}
	flow := GroupEvents([]*Event{base, observation("receiver-observation", "MOB", 1100, "a")})[0]
	if len(flow.Events) != 1 || flow.Events[0].Receiver != "MOB" || !flow.Events[0].ReceiverLink {
		t.Fatalf("receiver not linked: %+v", flow.Events)
	}
	flow = GroupEvents([]*Event{base, observation("receiver-observation", "MOB", 1100, "a"), observation("receiver-observation", "OTHER", 1100, "a")})[0]
	if flow.Events[0].Receiver != "" {
		t.Fatalf("an ambiguous receiver must stay unknown: %+v", flow.Events[0])
	}
	flow = GroupEvents([]*Event{base, observation("sender-observation", "MOB", 1100, "a")})[0]
	if flow.Events[0].Sender != "MOB" || !flow.Events[0].SenderLink {
		t.Fatalf("sender not linked: %+v", flow.Events[0])
	}
}

func TestMetricsCountInboundOnly(t *testing.T) {
	call := func(caller, service, code string, duration int64, status string) *Call {
		at := int64(1000)
		request := &Event{Kind: "request", Code: code, Time: ptr(at), Caller: caller, Service: service}
		response := &Event{Kind: "response", Code: code, Status: status, Time: ptr(at + duration)}
		d := duration
		return &Call{Caller: caller, Service: service, Messages: []*Event{request, response}, Duration: &d, Status: status, Complete: true}
	}
	flows := []*Flow{
		{Integrations: []*Call{call("Client", "Gateway", "PmtHistoryRq", 800, "200"), call("Gateway", "Wallet", "GetTrxRq", 300, "200")}},
		{Integrations: []*Call{call("Client", "Gateway", "PmtHistoryRq", 1000, "200")}},
		{Integrations: []*Call{call("MCC", "Gateway", "PmtHistoryRq", 1200, "200")}},
	}
	m := RequestMetrics(flows)
	if len(m.Rows) != 1 || m.Rows[0].Label != "PmtHistoryRq" || m.Rows[0].Samples != 3 || m.Rows[0].Average == nil || *m.Rows[0].Average != 1000 {
		t.Fatalf("unexpected rows: %+v", m.Rows)
	}
	if m.Totals.Calls != 3 || m.Totals.Measured != 3 || m.Totals.Slowest == nil || m.Totals.Slowest.Label != "PmtHistoryRq" {
		t.Fatalf("unexpected totals: %+v", m.Totals)
	}
}

func TestLatencyFormatting(t *testing.T) {
	cases := map[int64]string{0: "0 ms", 348: "348 ms", 1500: "1.50 s", 45200: "45.2 s", 60000: "1 min", 90000: "1 min 30 s"}
	for value, want := range cases {
		v := value
		if got := FormatLatency(&v); got != want {
			t.Errorf("FormatLatency(%d) = %q, want %q", value, got, want)
		}
	}
}
