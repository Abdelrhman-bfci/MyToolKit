package soapui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mytoolkit/internal/httpclient"
	"mytoolkit/internal/project"
	"mytoolkit/internal/wsdl"
)

func TestImport(t *testing.T) {
	before, _ := os.ReadFile("testdata/sample.xml")
	dir := filepath.Join(t.TempDir(), "my [x] project")
	if _, err := Import("testdata/sample.xml", dir); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile("testdata/sample.xml"); string(after) != string(before) {
		t.Fatal("the source file changed")
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Interfaces) != 2 || len(p.Mocks) != 1 {
		t.Fatalf("interfaces=%d mocks=%d", len(p.Interfaces), len(p.Mocks))
	}
	notes := strings.Join(p.ImportNotes, "\n")
	for _, w := range []string{"1 test suite", "start script"} {
		if !strings.Contains(notes, w) {
			t.Errorf("missing note %q in %q", w, notes)
		}
	}
	if v, _ := p.Lookup("#Project#P"); v != "v" {
		t.Errorf("property = %q", v)
	}
	var shop, rest *project.Interface
	for _, i := range p.Interfaces {
		if i.Kind == "soap" {
			shop = i
		} else {
			rest = i
		}
	}
	r := shop.Requests[0]
	b, err := r.Body()
	if err != nil || b != "<a>\n</a>" {
		t.Errorf("body %q %v", b, err)
	}
	if r.Name != "Req: 1/2" || r.SoapAction != "urn:buy" || len(r.Headers) != 1 || r.Headers[0].Value != "1&2" || r.Auth.Type != "basic" {
		t.Errorf("request %+v", r)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "interfaces", "ShopBinding", "requests", "Req_ 1_2.req.json"))
	if !strings.Contains(string(raw), "dpapi:") || strings.Contains(string(raw), "p&w") {
		t.Errorf("the password must be encrypted: %s", raw)
	}
	pr, err := httpclient.Prepare(*r, b, func(s string) (string, error) { return s, nil })
	if err != nil {
		t.Fatal(err)
	}
	auth := ""
	for _, h := range pr.Headers {
		if h.Name == "Authorization" {
			auth = h.Value
		}
	}
	if auth != "Basic dTpwJnc=" {
		t.Errorf("auth %q", auth)
	}
	q := rest.Requests[0]
	if pr, err = httpclient.Prepare(*q, "", func(s string) (string, error) { return s, nil }); err != nil || pr.URL != "http://h:1/api/item/7%208?q=d" {
		t.Errorf("url %q %v", pr.URL, err)
	}
	if shop.Operations[0].Input != "{urn:shop}buy" {
		t.Errorf("operation %+v", shop.Operations[0])
	}
	set, err := wsdl.ReadDir(shop.WSDLDir(), shop.RootWSDL)
	if err != nil {
		t.Fatal(err)
	}
	d, err := set.Parse()
	if err != nil {
		t.Fatal(err)
	}
	s := d.Sample(d.Bindings[0].Operations[0], "1.1", false)
	for _, w := range []string{`:buy v="2">`, "<Id>?</Id>", "Child repeats here", "<Kind>A&amp;B</Kind>", `="urn:shop"`} {
		if !strings.Contains(s, w) {
			t.Errorf("sample has no %q:\n%s", w, s)
		}
	}
	m := p.Mocks[0]
	o := m.Operations[0]
	if o.Dispatch != "SCRIPT" || o.DefaultResponse != "B" || o.Responses[0].DelayMs != 9999999999999999 || o.Responses[0].Status != 201 || len(o.Responses[0].Headers) != 1 {
		t.Errorf("mock %+v %+v", o, o.Responses[0])
	}
	if sc, _ := m.Script(o); strings.Contains(sc, `\r`) || !strings.Contains(sc, `return "A"`) {
		t.Errorf("script %q", sc)
	}
	if _, err := Import("testdata/sample.xml", dir); err == nil {
		t.Error("importing over an existing project must fail")
	}
}
