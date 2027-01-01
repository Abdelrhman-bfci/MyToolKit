package project

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// lock opens the file the way a scanner does, so nobody else can use it.
func lock(t *testing.T, path string) windows.Handle {
	t.Helper()
	n, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(n, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestBrieflyLockedFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.txt")
	if err := writeAtomic(f, []byte("one")); err != nil {
		t.Fatal(err)
	}
	h := lock(t, f)
	time.AfterFunc(80*time.Millisecond, func() { windows.CloseHandle(h) })
	if b, err := readFile(f); err != nil || string(b) != "one" {
		t.Errorf("read: %q %v", b, err)
	}
	h = lock(t, f)
	time.AfterFunc(80*time.Millisecond, func() { windows.CloseHandle(h) })
	if err := writeAtomic(f, []byte("two")); err != nil {
		t.Errorf("write: %v", err)
	}
	if b, _ := readFile(f); string(b) != "two" {
		t.Errorf("after write: %q", b)
	}
}

func TestLockedForGoodIsAnError(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "a.txt")
	if err := writeAtomic(f, []byte("one")); err != nil {
		t.Fatal(err)
	}
	h := lock(t, f)
	if _, err := readFile(f); err == nil {
		t.Error("read: expected an error")
	}
	if err := writeAtomic(f, []byte("two")); err == nil {
		t.Error("write: expected an error")
	}
	windows.CloseHandle(h)
	if b, _ := os.ReadFile(f); string(b) != "one" {
		t.Errorf("the old text was lost: %q", b)
	}
	if es, _ := os.ReadDir(d); len(es) != 1 {
		t.Errorf("temporary files were left: %v", es)
	}
	start := time.Now()
	if _, err := readFile(filepath.Join(d, "none")); err == nil || time.Since(start) > 500*time.Millisecond {
		t.Errorf("a missing file must fail at once: %v", err)
	}
}
