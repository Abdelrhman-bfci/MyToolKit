package fixgit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mytoolkit/internal/patch"
)

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "Pay.java"), []byte("class Pay {\n  void debit() {\n    send();\n  }\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "Pay.java")
	git("commit", "-q", "-m", "first")
	return dir
}

const diff = `diff --git a/Pay.java b/Pay.java
--- a/Pay.java
+++ b/Pay.java
@@ -1,4 +1,5 @@
 class Pay {
   void debit() {
+    if (account == null) return;
     send();
   }
 }
`

func TestApplyCommitsOnANewBranch(t *testing.T) {
	dir := repo(t)
	files, err := patch.Files(diff)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := Apply(dir, diff, files, "Guard the missing account", "fix/missing-account")
	if err != nil {
		t.Fatal(err)
	}
	if commit == "" {
		t.Fatalf("no commit was made")
	}
	if branch, ok := Branch(dir); !ok || branch != "fix/missing-account" {
		t.Fatalf("want the new branch, got %q", branch)
	}
	body, err := os.ReadFile(filepath.Join(dir, "Pay.java"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "account == null") {
		t.Fatalf("the change was not written:\n%s", body)
	}
	// A second run cannot reuse the branch that now exists.
	if _, err := Apply(dir, diff, files, "again", "fix/missing-account"); err == nil {
		t.Fatalf("the same branch name was used twice")
	}
}

func TestApplyRefusesABadBranchName(t *testing.T) {
	dir := repo(t)
	files, _ := patch.Files(diff)
	for _, name := range []string{"", "-x", "with space", "a~b"} {
		if _, err := Apply(dir, diff, files, "m", name); err == nil {
			t.Fatalf("branch %q was accepted", name)
		}
	}
}
