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

func TestPrettyXMLKeepsSpellingAndRefusesBrokenDocuments(t *testing.T) {
	raw := `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><PaymentAddRq><amount currency="EGP">250</amount><note>a &amp; b</note></PaymentAddRq></soap:Body></soap:Envelope>`
	out, err := PrettyXML(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"`, `<amount currency="EGP">250</amount>`, `a &amp; b`} {
		if !strings.Contains(out, want) {
			t.Fatalf("%q is missing from:\n%s", want, out)
		}
	}
	if strings.Count(out, "\n") < 3 {
		t.Fatalf("the document was not indented:\n%s", out)
	}
	if _, err := PrettyXML(`<a><b></a>`); err == nil {
		t.Fatalf("broken XML was accepted")
	}
	if _, err := PrettyXML(`<!DOCTYPE x><a/>`); err == nil {
		t.Fatalf("a DOCTYPE was accepted")
	}
}

func TestFormatLogXMLLeavesOtherLinesAlone(t *testing.T) {
	text := "[12/17/26 13:12:40:000 GMT+02:00] default task-16  Service FINE\nRequest Message Business Info: Msg Code: PayRq, Request UID: r1\n<Request><Header><MsgCode>PayRq</MsgCode></Header></Request>\nMessage sent by Gateway:"
	out := FormatLogXML(text)
	if !strings.Contains(out, "Request Message Business Info: Msg Code: PayRq, Request UID: r1") {
		t.Fatalf("a log line was changed:\n%s", out)
	}
	if !strings.Contains(out, "\n  <Header>\n    <MsgCode>PayRq</MsgCode>\n  </Header>") {
		t.Fatalf("the document was not indented:\n%s", out)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "Message sent by Gateway:") {
		t.Fatalf("the line after the document was lost:\n%s", out)
	}
}
