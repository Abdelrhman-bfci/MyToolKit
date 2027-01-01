package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mytoolkit/internal/oracle"
)

// The service here is a local one with invented answers.
func TestAssistant(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MYTOOLKIT_CONFIG", dir)
	var mu sync.Mutex
	var sent, deleted []string
	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == "DELETE":
			deleted = append(deleted, filepath.Base(r.URL.Path))
			fmt.Fprint(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/stream"):
			if strings.Contains(sent[len(sent)-1], "wait") {
				w.(http.Flusher).Flush()
				mu.Unlock()
				close(hold)
				<-r.Context().Done()
				mu.Lock()
				return
			}
			fmt.Fprint(w, "event: assistant\ndata: {\"text\":\"use 'HIDDEN_1'\"}\n\nevent: result\ndata: {\"status\":\"FINISHED\"}\n\n")
		case r.Method == "GET":
			fmt.Fprint(w, `{"status":"RUNNING"}`)
		default:
			b, _ := io.ReadAll(r.Body)
			if len(b) > 0 {
				sent = append(sent, string(b))
			}
			fmt.Fprint(w, `{"run":{"id":"run-1"}}`)
		}
	}))
	defer srv.Close()
	a := NewApp()
	a.ai.base = srv.URL

	if _, err := a.AskAI(Question{Chat: "1", Text: "hello"}); err == nil || len(sent) > 0 {
		t.Fatal("it must stay off without a key", err)
	}
	if err := a.SaveAISettings("secret-key-123", "m1"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "ai.json"))
	if strings.Contains(string(b), "secret-key-123") {
		t.Fatal("the key is readable in the file")
	}
	if err := a.SaveAISettings("", "m2"); err != nil {
		t.Fatal(err)
	}
	if s, _ := a.AISettings(); !s.HasKey || s.Model != "m2" {
		t.Error("an empty key must keep the old one", s)
	}

	live, err := a.SaveConnection(oracle.Conn{Name: "live", Host: "h", Port: 1, SID: "x", User: "u", Color: "red"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.AskAI(Question{Chat: "p", Conn: live, Text: "hello"}); err == nil || !strings.Contains(err.Error(), "production") || len(sent) > 0 {
		t.Fatal("production must be refused", err)
	}

	q := Question{Chat: "1", Text: "Why for 'Mona Samir'?", SQL: "select * from t where name = 'Mona Samir'", Error: "ORA-00942: table or view does not exist"}
	p, err := a.AIPreview(q)
	if err != nil || p.Hidden != 1 || strings.Contains(p.Text, "Mona") || !strings.Contains(p.Text, "ORA-00942") || len(sent) > 0 {
		t.Fatal(p, err)
	}
	r, err := a.AskAI(q)
	if err != nil || r.Text != "use 'Mona Samir'" || r.Sent != p.Text {
		t.Fatal(r, err)
	}
	var body struct{ Prompt struct{ Text string } }
	json.Unmarshal([]byte(sent[0]), &body)
	if body.Prompt.Text != p.Text {
		t.Error("the preview is not what was sent")
	}
	if r, err = a.AskAI(Question{Chat: "1", Text: "And now?"}); err != nil || r.Sent != "And now?" {
		t.Error("a follow-up sends only the question", r, err)
	}
	if c, _ := a.ai.read(); len(c.Open) != 1 {
		t.Error("the conversation is not on the list", c.Open)
	}

	go func() { <-hold; a.StopAI("2") }()
	if r, err = a.AskAI(Question{Chat: "2", Text: "wait"}); err != nil || !r.Stopped {
		t.Error(r, err)
	}
	a.CloseAIChat("1")
	a.ai.closeAll()
	for k := 0; k < 50; k++ {
		a.ai.mu.Lock()
		c, err := a.ai.read()
		a.ai.mu.Unlock()
		if err == nil && len(c.Open) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	a.ai.mu.Lock()
	c, _ := a.ai.read()
	a.ai.mu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	if l, _ := os.ReadDir(dir); len(l) != 2 { // ai.json and connections.json
		t.Error("unexpected files", l)
	}
	if len(deleted) != 2 || len(c.Open) != 0 {
		t.Error("conversations were left at the service", deleted, c.Open)
	}
}
