package patch

import (
	"strings"
	"testing"
)

const sample = `Here is the change.

diff --git a/src/Pay.java b/src/Pay.java
--- a/src/Pay.java
+++ b/src/Pay.java
@@ -10,3 +10,4 @@ class Pay {
   void debit() {
+    if (account == null) return;
     send();
   }
`

func TestReadsAProposedChange(t *testing.T) {
	files, err := Files(sample)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].NewPath != "src/Pay.java" || files[0].Added != 1 || files[0].Hunks != 1 {
		t.Fatalf("unexpected files: %+v", files)
	}
	if err := Check(files, []string{"src/Pay.java"}); err != nil {
		t.Fatalf("an approved file was refused: %v", err)
	}
	if err := Check(files, []string{"src/Other.java"}); err == nil {
		t.Fatalf("a file that was not approved was accepted")
	}
}

func TestRefusesWhatItCannotReview(t *testing.T) {
	if _, err := Files("no change here"); err == nil {
		t.Fatalf("an empty answer was accepted")
	}
	binary := "diff --git a/logo.png b/logo.png\nGIT binary patch\nliteral 4\n"
	if _, err := Files(binary); err == nil {
		t.Fatalf("a binary change was accepted")
	}
	escape := "diff --git a/../../etc/passwd b/../../etc/passwd\n--- a/../../etc/passwd\n+++ b/../../etc/passwd\n@@ -1,1 +1,2 @@\n+x\n"
	files, err := Files(escape)
	if err != nil {
		t.Fatal(err)
	}
	if err := Check(files, []string{"../../etc/passwd"}); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("a path outside the folder was accepted: %v", err)
	}
}
