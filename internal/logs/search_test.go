package logs

import "testing"

func TestSearchBodiesFindsTextInsidePayloads(t *testing.T) {
	flows := []*Flow{
		{ID: "f1", Code: "AuthRq", Start: at(1000), Events: []*Event{
			{Kind: "request", Code: "AuthRq", Payload: &Payload{ID: 7}},
			{Kind: "response", Code: "AuthRs", Payload: &Payload{ID: 8}},
		}},
		{ID: "f2", Code: "PmtRq", Start: at(2000), Events: []*Event{
			{Kind: "request", Code: "PmtRq", Payload: &Payload{ID: 9}},
		}},
	}
	bodies := map[int]string{
		7: "<AuthRq>\n  <pan>5123450000008821</pan>\n</AuthRq>",
		8: "<AuthRs>\n  <status>200</status>\n</AuthRs>",
		9: "<PmtRq>\n  <pan>5123450000008821</pan>\n  <pan>5123450000008821</pan>\n</PmtRq>",
	}
	matches := SearchBodies(flows, bodies, "5123450000008821")
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want one per flow", len(matches))
	}
	// Newest flow first.
	if matches[0].ID != "f2" || matches[0].Line != 2 || matches[0].Count != 2 {
		t.Fatalf("first match = %+v, want f2 line 2 counting 2", matches[0])
	}
	if matches[0].Where != "request" {
		t.Fatalf("where = %q, want request", matches[0].Where)
	}
	if matches[0].Snippet != "<pan>5123450000008821</pan>" {
		t.Fatalf("snippet = %q", matches[0].Snippet)
	}
	if matches[1].ID != "f1" {
		t.Fatalf("second match = %+v, want f1", matches[1])
	}
}

func TestSearchBodiesIsCaseInsensitiveAndIgnoresEmptyQueries(t *testing.T) {
	flows := []*Flow{{ID: "f1", Events: []*Event{{Kind: "response", Payload: &Payload{ID: 1}}}}}
	bodies := map[int]string{1: "<Status>Internal Error</Status>"}
	if got := SearchBodies(flows, bodies, "internal error"); len(got) != 1 || got[0].Where != "response" {
		t.Fatalf("matches = %+v, want one response match", got)
	}
	if got := SearchBodies(flows, bodies, "   "); got != nil {
		t.Fatalf("blank query returned %d matches", len(got))
	}
	if got := SearchBodies(flows, bodies, "nothing here"); got != nil {
		t.Fatalf("absent term returned %d matches", len(got))
	}
}
