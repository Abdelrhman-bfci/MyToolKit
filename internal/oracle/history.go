package oracle

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Past is a statement that was run before.
type Past struct {
	Time  time.Time `json:"time"`
	Conn  string    `json:"conn"`
	SQL   string    `json:"sql"`
	Ms    int64     `json:"ms"`
	Error string    `json:"error,omitempty"`
}

const maxPast = 2000

// History is a file with one JSON line for each statement.
type History struct {
	mu   sync.Mutex
	file string
	list []Past
	read bool
}

func OpenHistory(file string) *History { return &History{file: file} }

func (h *History) load() {
	if h.read {
		return
	}
	h.read = true
	f, err := os.Open(h.file)
	if err != nil {
		return
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 8<<20)
	for sc.Scan() {
		var p Past
		if json.Unmarshal(sc.Bytes(), &p) == nil {
			h.list = append(h.list, p)
		}
	}
	f.Close()
	if len(h.list) > maxPast+500 { // shorten the file now and then
		h.list = slices.Clone(h.list[len(h.list)-maxPast:])
		var sb strings.Builder
		for _, p := range h.list {
			b, _ := json.Marshal(p)
			sb.Write(b)
			sb.WriteByte('\n')
		}
		if os.WriteFile(h.file+".tmp", []byte(sb.String()), 0o600) == nil {
			_ = os.Rename(h.file+".tmp", h.file)
		}
	}
}

var hasPassword = regexp.MustCompile(`(?i)\bidentified\s+by\b|\bpassword\b`)

// Add stores a statement. Statements that set a password are left out.
func (h *History) Add(p Past) {
	if hasPassword.MatchString(p.SQL) || len(p.SQL) > 1<<20 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	h.list = append(h.list, p)
	b, _ := json.Marshal(p)
	_ = os.MkdirAll(filepath.Dir(h.file), 0o755)
	f, err := os.OpenFile(h.file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	f.Close()
}

// Find gives the newest statements that contain the text, each one once.
func (h *History) Find(text string) []Past {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	out := []Past{}
	seen := map[string]bool{}
	text = strings.ToLower(text)
	for i := len(h.list) - 1; i >= 0 && len(out) < 200; i-- {
		p := h.list[i]
		if seen[p.Conn+"\x00"+p.SQL] || !strings.Contains(strings.ToLower(p.SQL+" "+p.Conn), text) {
			continue
		}
		seen[p.Conn+"\x00"+p.SQL] = true
		out = append(out, p)
	}
	return out
}
