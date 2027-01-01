package logs

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Recent is one selection of files the reader opened before.
type Recent struct {
	ID       string   `json:"id"`
	OpenedAt int64    `json:"openedAt"`
	Files    []string `json:"files"`
}

// History keeps the last selections on this device. Only paths and times are
// written: log content and payloads never reach the file.
type History struct {
	file string
	now  func() time.Time
}

type historyFile struct {
	Entries []Recent `json:"entries"`
	// Restore asks the window to reopen the newest selection at startup.
	Restore bool `json:"restore"`
}

// NewHistory reads and writes the list in the given folder.
func NewHistory(dir string) *History {
	return &History{file: filepath.Join(dir, "recent-logs.json"), now: time.Now}
}

// List gives the selections, newest first.
func (h *History) List() []Recent {
	b, err := os.ReadFile(h.file)
	if err != nil {
		return nil
	}
	var data historyFile
	if json.Unmarshal(b, &data) != nil {
		return nil
	}
	var out []Recent
	for _, entry := range data.Entries {
		if entry.ID == "" || len(entry.Files) == 0 {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// Record puts a selection at the top of the list. A selection opened again
// keeps its entry instead of making a second one.
func (h *History) Record(files []string) error {
	entries := h.List()
	id := ""
	for i, entry := range entries {
		if sameFiles(entry.Files, files) {
			id = entry.ID
			entries = append(entries[:i], entries[i+1:]...)
			break
		}
	}
	if id == "" {
		id = newID()
	}
	entries = append([]Recent{{ID: id, OpenedAt: h.now().UnixMilli(), Files: files}}, entries...)
	if len(entries) > 20 {
		entries = entries[:20]
	}
	return h.save(entries, h.Restore())
}

// Remove forgets one selection. The files are left as they are.
func (h *History) Remove(id string) error {
	var kept []Recent
	for _, entry := range h.List() {
		if entry.ID != id {
			kept = append(kept, entry)
		}
	}
	return h.save(kept, h.Restore())
}

// Clear forgets every selection.
func (h *History) Clear() error { return h.save(nil, h.Restore()) }

// Restore reports whether the newest selection is reopened at startup.
func (h *History) Restore() bool {
	b, err := os.ReadFile(h.file)
	if err != nil {
		return false
	}
	var data historyFile
	if json.Unmarshal(b, &data) != nil {
		return false
	}
	return data.Restore
}

// SetRestore keeps the startup preference with the list.
func (h *History) SetRestore(on bool) error { return h.save(h.List(), on) }

// Find gives the files of one entry.
func (h *History) Find(id string) ([]string, bool) {
	for _, entry := range h.List() {
		if entry.ID == id {
			return entry.Files, true
		}
	}
	return nil, false
}

func (h *History) save(entries []Recent, restore bool) error {
	if err := os.MkdirAll(filepath.Dir(h.file), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(historyFile{Entries: entries, Restore: restore})
	if err != nil {
		return err
	}
	temp := h.file + ".tmp"
	if err := os.WriteFile(temp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, h.file)
}

func sameFiles(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprint(time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
