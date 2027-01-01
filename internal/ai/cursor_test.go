package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake behaves like Cursor's published API description. Nothing leaves this PC.
type fake struct {
	mu      sync.Mutex
	calls   []string
	bodies  []map[string]any
	streams int
	stream  func(n int, w http.ResponseWriter, r *http.Request)
	status  string
	create  func(w http.ResponseWriter, r *http.Request) bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer good" {
		w.WriteHeader(401)
		fmt.Fprint(w, `{"code":"error","message":"Invalid User API Key"}`)
		return
	}
	switch p := r.URL.Path; {
	case p == "/v1/me":
		fmt.Fprint(w, `{"apiKeyName":"Test key","createdAt":"2026-12-31T00:00:00Z"}`)
	case p == "/v1/models":
		fmt.Fprint(w, `{"items":[{"id":"composer-2","displayName":"Composer 2"}]}`)
	case strings.HasSuffix(p, "/stream"):
		f.mu.Lock()
		f.streams++
		n := f.streams
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		f.stream(n, w, r)
	case r.Method == "POST" && (p == "/v1/agents" || strings.HasSuffix(p, "/runs")):
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.bodies = append(f.bodies, b)
		f.mu.Unlock()
		if f.create != nil && f.create(w, r) {
			return
		}
		w.WriteHeader(201)
		fmt.Fprint(w, `{"agent":{"id":"bc-1"},"run":{"id":"run-1","status":"CREATING"}}`)
	case r.Method == "GET":
		fmt.Fprintf(w, `{"id":"run-1","status":%q,"result":"whole answer"}`, f.status)
	default:
		fmt.Fprint(w, `{"id":"x"}`)
	}
}

func (f *fake) did(call string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, call) {
			return true
		}
	}
	return false
}

func put(w http.ResponseWriter, s string) { fmt.Fprint(w, s); w.(http.Flusher).Flush() }

func start(t *testing.T, f *fake) *Client {
	s := httptest.NewServer(f)
	t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
	return &Client{Base: s.URL, Key: "good"}
}

func nothing(string, string) {}

func TestAsk(t *testing.T) {
	f := &fake{stream: func(n int, w http.ResponseWriter, r *http.Request) {
		put(w, "event: status\ndata: {\"runId\":\"run-1\",\"status\":\"RUNNING\"}\n\n: note\n\nid: 1\nevent: thinking\ndata: {\"text\":\"hm\"}\n\nid: 2\nevent: assistant\ndata: {\"text\":\"Hel\"}\n\n")
		put(w, "id: 3\r\nevent: assistant\r\ndata: {\"text\":\"lo\"}\r\n\r\nevent: heartbeat\ndata: {}\n\nevent: result\ndata: {\"status\":\"FINISHED\",\"text\":\"Hello\"}\n\nevent: done\ndata: {}\n\n")
	}}
	c := start(t, f)
	var seen []string
	got, made, err := c.Ask(context.Background(), "bc-1", true, "composer-2", "Hi", func(t, s string) { seen = append(seen, s+":"+t) })
	if err != nil || !made || got != "Hello" || strings.Join(seen, " ") != "starting: thinking: writing:Hel writing:Hello" {
		t.Fatal(got, made, err, seen)
	}
	b := f.bodies[0]
	if b["agentId"] != "bc-1" || b["repos"] != nil || fmt.Sprint(b["prompt"], b["model"]) != "map[text:Hi] map[id:composer-2]" {
		t.Error(b)
	}
	if _, _, err = c.Ask(context.Background(), "bc-1", false, "", "More", nothing); err != nil || !f.did("POST /v1/agents/bc-1/runs") {
		t.Error(err)
	}
	if b = f.bodies[1]; len(b) != 1 {
		t.Error("a follow-up holds only the prompt", b)
	}
}

func TestBrokenLine(t *testing.T) {
	f := &fake{status: "RUNNING"}
	f.stream = func(n int, w http.ResponseWriter, r *http.Request) {
		if n == 1 {
			put(w, "id: 7\nevent: assistant\ndata: {\"text\":\"one \"}\n\nid: 8\nevent: assistant\ndata: {\"text\":\"lost\"}\n") // cut in the middle
			return
		}
		if r.Header.Get("Last-Event-ID") != "7" {
			t.Error("must go on after the last whole event", r.Header)
		}
		put(w, "id: 8\nevent: assistant\ndata: {\"text\":\"two\"}\n\nevent: result\ndata: {\"status\":\"FINISHED\"}\n\n")
	}
	if got, _, err := start(t, f).Ask(context.Background(), "bc-1", true, "", "Hi", nothing); got != "one two" || err != nil {
		t.Error(got, err)
	}
	f = &fake{status: "FINISHED", stream: func(int, http.ResponseWriter, *http.Request) {}}
	if got, _, err := start(t, f).Ask(context.Background(), "bc-1", true, "", "Hi", nothing); got != "whole answer" || err != nil {
		t.Error(got, err)
	}
}

func TestQuietLine(t *testing.T) {
	f := &fake{status: "FINISHED", stream: func(n int, w http.ResponseWriter, r *http.Request) { put(w, ": hello\n\n"); <-r.Context().Done() }}
	c := start(t, f)
	c.Quiet = 200 * time.Millisecond
	if got, _, err := c.Ask(context.Background(), "bc-1", true, "", "Hi", nothing); got != "whole answer" || err != nil {
		t.Error(got, err)
	}
}

func TestStop(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	f := &fake{status: "RUNNING", stream: func(n int, w http.ResponseWriter, r *http.Request) {
		put(w, "event: assistant\ndata: {\"text\":\"part\"}\n\n")
		<-r.Context().Done()
	}}
	got, made, err := start(t, f).Ask(ctx, "bc-1", true, "", "Hi", func(t, s string) {
		if t == "part" {
			stop()
		}
	})
	if !errors.Is(err, context.Canceled) || !made || got != "part" || !f.did("POST /v1/agents/bc-1/runs/run-1/cancel") {
		t.Error(got, made, err, f.calls)
	}
}

func TestProblems(t *testing.T) {
	for _, x := range []struct {
		status     int
		body, want string
	}{
		{403, `{"error":{"code":"plan_required","message":"Upgrade"}}`, "may not ask questions through Cursor. Cursor says: Upgrade"},
		{429, `{"error":{"code":"rate_limit_exceeded","message":""}}`, "Too many questions at the moment. Try again in 7 seconds"},
		{429, `{"error":{"code":"usage_limit_exceeded","message":""}}`, "usage limit"},
		{499, `<!--Detected and blocked with Kaspersky Lab-->`, "Ask IT to allow api.cursor.com"},
		{500, `oops`, "status 500"},
	} {
		f := &fake{create: func(w http.ResponseWriter, r *http.Request) bool {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(x.status)
			fmt.Fprint(w, x.body)
			return true
		}}
		_, made, err := start(t, f).Ask(context.Background(), "bc-1", true, "", "Hi", nothing)
		if err == nil || made || !strings.Contains(err.Error(), x.want) {
			t.Error(x.status, made, err)
		}
	}
	c := start(t, &fake{})
	if n, m, err := c.Check(context.Background()); n != "Test key" || len(m) != 1 || m[0].Name != "Composer 2" || err != nil {
		t.Error(n, m, err)
	}
	c.Key = "bad-secret"
	if _, _, err := c.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "did not accept the key") || strings.Contains(err.Error(), "bad-secret") {
		t.Error(err)
	}
	f := &fake{status: "ERROR", stream: func(n int, w http.ResponseWriter, r *http.Request) {
		put(w, "event: error\ndata: {\"code\":\"x\",\"message\":\"model is down\"}\n\n")
	}}
	if _, _, err := start(t, f).Ask(context.Background(), "bc-1", true, "", "Hi", nothing); err == nil || !strings.Contains(err.Error(), "model is down") {
		t.Error(err)
	}
}
