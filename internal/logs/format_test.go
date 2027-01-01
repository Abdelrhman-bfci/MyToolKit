package logs

import (
	"strings"
	"testing"
)

func TestPrettyJSONKeepsWhatItWasGiven(t *testing.T) {
	raw := `{"amount":250.00,"id":12345678901234567890,"code":"A","code":"B"}`
	out, err := PrettyJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"250.00", "12345678901234567890", "\"code\": \"A\"", "\"code\": \"B\""} {
		if !strings.Contains(out, want) {
			t.Fatalf("%q is missing from:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "\n  \"amount\"") {
		t.Fatalf("the document was not indented:\n%s", out)
	}
	if _, err := PrettyJSON("{not json"); err == nil {
		t.Fatalf("invalid JSON was accepted")
	}
}
