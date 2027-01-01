// Package patch reads a unified diff and checks that it only touches the files
// that were approved, so a proposed fix can never reach another file.
package patch

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// File is one file the diff changes.
type File struct {
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	New     bool   `json:"new,omitempty"`
	Deleted bool   `json:"deleted,omitempty"`
	Hunks   int    `json:"hunks"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

var (
	headerRx = regexp.MustCompile(`^diff --git a/(.+?) b/(.+)$`)
	oldRx    = regexp.MustCompile(`^--- (?:a/)?(.+)$`)
	newRx    = regexp.MustCompile(`^\+\+\+ (?:b/)?(.+)$`)
	hunkRx   = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+\d+(?:,\d+)? @@`)
)

// Files reads the file list out of a diff. It refuses anything it does not
// recognise rather than guessing at what a model meant.
func Files(diff string) ([]File, error) {
	var files []File
	var current *File
	inHunk := false
	for _, line := range strings.Split(strings.ReplaceAll(diff, "\r\n", "\n"), "\n") {
		switch {
		case headerRx.MatchString(line):
			m := headerRx.FindStringSubmatch(line)
			files = append(files, File{OldPath: m[1], NewPath: m[2]})
			current = &files[len(files)-1]
			inHunk = false
		case oldRx.MatchString(line) && current != nil && current.Hunks == 0:
			current.OldPath = strings.TrimPrefix(oldRx.FindStringSubmatch(line)[1], "a/")
			if current.OldPath == "/dev/null" {
				current.New = true
			}
		case newRx.MatchString(line) && current != nil && current.Hunks == 0:
			current.NewPath = strings.TrimPrefix(newRx.FindStringSubmatch(line)[1], "b/")
			if current.NewPath == "/dev/null" {
				current.Deleted = true
			}
		case hunkRx.MatchString(line):
			if current == nil {
				return nil, errors.New("the diff has a change before any file")
			}
			current.Hunks++
			inHunk = true
		case strings.HasPrefix(line, "GIT binary patch"), strings.HasPrefix(line, "Binary files"):
			return nil, errors.New("the proposed change includes a binary file, which cannot be reviewed here")
		case inHunk && strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			current.Added++
		case inHunk && strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			current.Removed++
		}
	}
	if len(files) == 0 {
		return nil, errors.New("no change was found in the answer")
	}
	for _, f := range files {
		if f.Hunks == 0 {
			return nil, fmt.Errorf("the change to %s has no lines", f.NewPath)
		}
	}
	return files, nil
}

// Check reports whether every path stays inside the folder and was approved.
func Check(files []File, approved []string) error {
	allowed := map[string]bool{}
	for _, name := range approved {
		allowed[path.Clean(name)] = true
	}
	for _, f := range files {
		target := f.NewPath
		if f.Deleted {
			target = f.OldPath
		}
		for _, candidate := range []string{f.OldPath, target} {
			if candidate == "" || candidate == "/dev/null" {
				continue
			}
			clean := path.Clean(candidate)
			if strings.HasPrefix(clean, "..") || path.IsAbs(clean) || strings.Contains(clean, "\\") {
				return fmt.Errorf("%s is outside the project folder", candidate)
			}
			if !allowed[clean] {
				return fmt.Errorf("%s was not one of the approved files", candidate)
			}
		}
	}
	return nil
}
