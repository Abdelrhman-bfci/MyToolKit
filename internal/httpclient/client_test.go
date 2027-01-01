package httpclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mytoolkit/internal/project"
)

func same(s string) (string, error) { return strings.ReplaceAll(s, "${v}", "1"), nil }

func TestSend(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			return
		}
		if r.URL.Path == "/ar" {
			w.Header().Set("Content-Type", "text/plain; charset=windows-1256")
			_, _ = w.Write([]byte{0xe3, 0xd1})
			return
		}
		w.WriteHeader(202)
		_, _ = io.WriteString(w, r.Header.Get("SOAPAction")+r.Header.Get("Content-Type")+string(b))
	}))
	defer srv.Close()
	r := project.Request{Kind: "soap", Method: "POST", URL: srv.URL + "/", SoapAction: "urn:a", SkipTLS: true}
	do := func(ctx context.Context, r project.Request) *Result {
		p, err := Prepare(r, "<a>${v}</a>", same)
		if err != nil {
			t.Fatal(err)
		}
		return Send(ctx, r, p)
	}
	if x := do(context.Background(), r); x.Status != 202 || x.Body != `"urn:a"text/xml;charset=UTF-8<a>1</a>` {
		t.Errorf("%+v", x)
	}
	r.SkipTLS = false
	if x := do(context.Background(), r); x.Error == "" {
		t.Error("an unknown certificate must be refused by default")
	}
	r.SkipTLS, r.URL = true, srv.URL+"/ar"
	if x := do(context.Background(), r); x.Body != "مر" {
		t.Errorf("arabic %q", x.Body)
	}
	r.URL, r.TimeoutMs = srv.URL+"/slow", 150
	if x := do(context.Background(), r); !strings.Contains(x.Error, "150 ms") {
		t.Errorf("timeout %q", x.Error)
	}
	r.TimeoutMs = 0
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	if x := do(ctx, r); x.Error != "Cancelled" {
		t.Errorf("cancel %q", x.Error)
	}
}

func TestWSSE(t *testing.T) {
	now := time.Now()
	for in, want := range map[string]string{
		`<s:Envelope xmlns:s="u"><s:Header/><s:Body/></s:Envelope>`:            `<s:Header><wsse:Security`,
		`<s:Envelope xmlns:s="u"><s:Header a="1"><x/></s:Header></s:Envelope>`: `<s:Header a="1"><wsse:Security`,
		`<Envelope xmlns="u"><Body/></Envelope>`:                               `<Envelope xmlns="u"><Header><wsse:Security`,
	} {
		out, err := addWSSE(in, "u&", "p<", false, now)
		if err != nil || !strings.Contains(out, want) || !strings.Contains(out, "u&amp;") || !strings.Contains(out, "p&lt;") {
			t.Errorf("%s: %v %s", in, err, out)
		}
	}
	out, _ := addWSSE(`<Envelope><Body/></Envelope>`, "u", "secret", true, now)
	if strings.Contains(out, "secret") || !strings.Contains(out, "PasswordDigest") {
		t.Error("the digest must hide the password")
	}
	if _, err := addWSSE("{}", "u", "p", false, now); err == nil {
		t.Error("a body without an envelope must fail")
	}
}

func TestCurlQuotes(t *testing.T) {
	p := &Prepared{Method: "POST", URL: "http://h/?a=1&b=2", Body: "it's"}
	if c := p.Curl(true); !strings.Contains(c, `'it'\''s'`) || !strings.Contains(c, " -k") {
		t.Error(c)
	}
}
