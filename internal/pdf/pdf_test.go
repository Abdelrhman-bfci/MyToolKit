package pdf

import (
	"bytes"
	"strings"
	"testing"
)

func sample() Doc {
	return Doc{
		Title:    "GetCustRs · 2031402d-e56b-4d1e-afb8-2643fce6f523",
		Subtitle: "Complete · 200 · 12.1 s · gateway.log",
		Footer:   "Exported from the log explorer on 2 Jan 2027, 00:20. The payloads are the lines the log carried, nothing else was added.",
		Sections: []Section{
			{Kind: "facts", Heading: "Flow", Facts: [][]string{
				{"Request", "GetCustRs"},
				{"State", "Complete · 200"},
				{"Duration", "12.1 s"},
			}},
			{Kind: "table", Heading: "Calls (2)", Columns: []string{"Call", "Request", "Time", "Status"}, Rows: [][]string{
				{"Client → Gateway", "2031402d-e56b-4d1e-afb8-2643fce6f523", "12.1 s", "200"},
				{"Gateway → Wallet (Source of Fund)", "84e0b002-69ab-46e5-8212-99b678ff7f56", "11.9 s", "200"},
			}},
			{Kind: "list", Heading: "Issues (0)", Items: nil},
			{Kind: "code", Heading: "Request · Client → Gateway · AuthRq", Note: "17 Dec 13:49:29 · XML", Code: "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<soap:Envelope>\n  <pan>512345******8821</pan>\n</soap:Envelope>"},
		},
	}
}

func TestBuildWritesAPDFWithEveryPageAndFont(t *testing.T) {
	file := Build(sample())
	if !bytes.HasPrefix(file, []byte("%PDF-1.4")) {
		t.Fatal("the file does not start with a PDF header")
	}
	if !bytes.HasSuffix(bytes.TrimSpace(file), []byte("%%EOF")) {
		t.Fatal("the file does not end with the PDF trailer marker")
	}
	text := string(file)
	for _, want := range []string{"/Type /Catalog", "/Type /Pages", "/BaseFont /Helvetica", "/BaseFont /Helvetica-Bold", "/BaseFont /Courier", "startxref", "/Title (GetCustRs"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the file is missing %q", want)
		}
	}
	// The xref offset points at the xref table.
	at := strings.LastIndex(text, "startxref")
	if at < 0 {
		t.Fatal("no startxref")
	}
	var offset int
	if _, err := fmtSscan(strings.TrimSpace(text[at+len("startxref"):]), &offset); err != nil {
		t.Fatalf("startxref offset: %v", err)
	}
	if offset <= 0 || offset >= len(text) || !strings.HasPrefix(text[offset:], "xref") {
		t.Fatalf("startxref does not point at the xref table (%d)", offset)
	}
	if !strings.Contains(text, "Page 1 of") {
		t.Fatal("the footer does not say which page it is")
	}
}

func TestBuildPaginatesALongDocument(t *testing.T) {
	doc := Doc{Title: "Long", Footer: "note"}
	long := strings.Repeat("A line of a body that keeps going for a while, with numbers 1234567890 in it.\n", 400)
	doc.Sections = []Section{{Kind: "code", Heading: "Body", Code: long}}
	file := string(Build(doc))
	if !strings.Contains(file, "Page 2 of") {
		t.Fatal("a long document should run onto a second page")
	}
	pages := strings.Count(file, "/Type /Page ")
	if pages < 3 {
		t.Fatalf("pages = %d, want at least 3", pages)
	}
}

func TestSanitizeKeepsTextWithinTheBaseFonts(t *testing.T) {
	got := string(Sanitize("Client → Gateway · 12.1 s — ok…"))
	if strings.ContainsAny(got, "→·—…") {
		t.Fatalf("sanitize left characters the fonts cannot draw: %q", got)
	}
	if !strings.Contains(got, "->") {
		t.Fatalf("an arrow should become an ASCII arrow: %q", got)
	}
	if got := string(Sanitize("مرحبا")); strings.Contains(got, "?") == false {
		t.Fatalf("a script the fonts cannot draw should become placeholders: %q", got)
	}
}

func TestEscapeProtectsParenthesesAndBackslashes(t *testing.T) {
	if got := Escape("a (b) c\\d"); got != `a \(b\) c\\d` {
		t.Fatalf("escape = %q", got)
	}
}

func fmtSscan(s string, v *int) (int, error) {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		*v = *v*10 + int(c-'0')
		n++
	}
	if n == 0 {
		return 0, errNoNumber
	}
	return n, nil
}

var errNoNumber = &numberError{}

type numberError struct{}

func (*numberError) Error() string { return "no number" }
