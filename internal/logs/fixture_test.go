package logs

import (
	"os"
	"testing"
)

// The reference log is a real gateway log: it is not in the repository, so the
// tests that read it run only where it has been placed by hand.
const referenceLog = "testdata/gateway.log"

// readReferenceLog returns the log, or skips the test when it is not there.
func readReferenceLog(t *testing.T) []byte {
	t.Helper()
	text, err := os.ReadFile(referenceLog)
	if err != nil {
		t.Skipf("%s is not in this checkout (it is a real log and is not committed): %v", referenceLog, err)
	}
	return text
}
