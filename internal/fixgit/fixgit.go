// Package fixgit puts an approved change on a new branch and commits it here.
// It never pushes, and it only stages the files the change named.
package fixgit

import (
	"errors"
	"os"
	"os/exec"
	"strings"

	"mytoolkit/internal/patch"
)

// Branch says whether the folder is a repository and which branch is checked out.
func Branch(dir string) (string, bool) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// Apply creates the branch, applies the diff and commits it. It returns the
// short commit id. A rejected step leaves the branch where it was.
func Apply(dir, diff string, files []patch.File, message, branch string) (string, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return "", errors.New("give the new branch a name")
	}
	if strings.HasPrefix(branch, "-") || strings.ContainsAny(branch, " ~^:?*[\\") {
		return "", errors.New("that branch name cannot be used")
	}
	if _, ok := Branch(dir); !ok {
		return "", errors.New("this folder is not a Git repository")
	}
	if strings.TrimSpace(message) == "" {
		message = "Fix the issue seen in the log"
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		text := strings.TrimSpace(string(out))
		if err != nil {
			if text == "" {
				text = err.Error()
			}
			return text, errors.New(text)
		}
		return text, nil
	}
	if _, err := run("checkout", "-b", branch); err != nil {
		return "", err
	}
	file, err := os.CreateTemp("", "mytoolkit-*.patch")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	if _, err := file.WriteString(diff); err != nil {
		file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	if _, err := run("apply", "--whitespace=nowarn", file.Name()); err != nil {
		return "", err
	}
	var names []string
	for _, f := range files {
		name := f.NewPath
		if f.Deleted {
			name = f.OldPath
		}
		if name == "" || name == "/dev/null" {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return "", errors.New("the change names no file")
	}
	if _, err := run(append([]string{"add", "--"}, names...)...); err != nil {
		return "", err
	}
	if _, err := run("commit", "-m", message); err != nil {
		return "", err
	}
	return run("rev-parse", "--short", "HEAD")
}
