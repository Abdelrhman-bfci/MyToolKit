package mock

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mytoolkit/internal/project"
	"mytoolkit/internal/soapui"
)

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func call(t *testing.T, method, url, body string, h map[string]string) (int, string, http.Header) {
	t.Helper()
	r, _ := http.NewRequest(method, url, strings.NewReader(body))
	for k, v := range h {
		r.Header.Set(k, v)
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

func restMock(t *testing.T) (*project.Project, *project.Mock) {
	p, err := project.Create(filepath.Join(t.TempDir(), "p"), "p")
	if err != nil {
		t.Fatal(err)
	}
	m := &project.Mock{Name: "m", Kind: "rest", Port: freePort(t), Path: "/base"}
	if err := p.AddMock(m); err != nil {
		t.Fatal(err)
	}
	return p, m
}

func addOp(t *testing.T, m *project.Mock, o *project.MockOperation, script string, names ...string) {
	t.Helper()
	if err := m.AddOp(o, script); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := m.AddResponse(o, &project.MockResponse{Name: n, MediaType: "text/plain"}, n+" ${v}"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDispatchStyles(t *testing.T) {
	p, m := restMock(t)
	p.Properties = []project.KV{{Name: "v", Value: "x"}}
	addOp(t, m, &project.MockOperation{Name: "seq", Method: "GET", Path: "/seq"}, "", "a", "b")
	addOp(t, m, &project.MockOperation{Name: "rnd", Method: "GET", Path: "/rnd", Dispatch: "RANDOM"}, "", "a", "b")
	addOp(t, m, &project.MockOperation{Name: "id", Method: "GET", Path: "/item/{id}"}, "", "templ")
	addOp(t, m, &project.MockOperation{Name: "q", Method: "POST", Path: "/q", Dispatch: "QUERY_MATCH", DefaultResponse: "d", Rules: []project.Rule{
		{Name: "off", Query: "//k", Value: "1", Response: "d", Disabled: true}, {Name: "one", Query: "//k", Value: "1", Response: "a"}}}, "", "a", "d")
	addOp(t, m, &project.MockOperation{Name: "x", Method: "POST", Path: "/x", Dispatch: "XPATH"}, "", "a", "b")
	m.Operations[4].XPath = "//k"
	addOp(t, m, &project.MockOperation{Name: "s", Method: "POST", Path: "/s", Dispatch: "SCRIPT"},
		"def j = new groovy.json.JsonSlurper().parseText(mockRequest.requestContent)\nrequestContext.v = mockRequest.requestHeaders.get('X-H')[0] + mockRequest.request.getQueryString()\nlog.info 'hi'\nreturn j.name", "a", "b")
	addOp(t, m, &project.MockOperation{Name: "bad", Method: "GET", Path: "/bad", Dispatch: "SCRIPT"}, "def a = 1\nfoo()", "a")
	g := NewManager()
	if err := g.Start(p, m.ID); err != nil {
		t.Fatal(err)
	}
	defer g.StopAll()
	u := fmt.Sprintf("http://127.0.0.1:%d/base", m.Port)
	check := func(method, path, body string, status int, want string) {
		t.Helper()
		if s, b, _ := call(t, method, u+path, body, map[string]string{"X-H": "h"}); s != status || !strings.Contains(b, want) {
			t.Errorf("%s %s: %d %q, want %d %q", method, path, s, b, status, want)
		}
	}
	check("GET", "/seq", "", 200, "a x")
	check("GET", "/seq", "", 200, "b x")
	check("GET", "/seq", "", 200, "a x")
	check("GET", "/rnd", "", 200, " x")
	check("GET", "/item/9", "", 200, "templ")
	check("POST", "/q", "<r><k>1</k></r>", 200, "a x")
	check("POST", "/q", "<r><k>2</k></r>", 200, "d x")
	check("POST", "/x", "<r><k>b</k></r>", 200, "b x")
	check("POST", "/x", "<r><k>zz</k></r>", 500, "not a response")
	check("POST", "/s?q=1", `{"name":"b"}`, 200, "b hq=1")
	check("GET", "/bad", "", 500, "line 2")
	check("GET", "/none", "", 404, "")
	check("DELETE", "/seq", "", 405, "")

	// An edit is used by the next call, without a restart.
	p.Mu.Lock()
	r := m.Operations[2].Responses[0]
	r.Status = 418
	_ = m.SaveBody(m.Operations[2], r, "changed")
	p.Mu.Unlock()
	check("GET", "/item/1", "", 418, "changed")

	if e := g.Log(); len(e) != 14 || e[9].Notes[0] != "info: hi" || g.Entry(e[9].ID).Body != `{"name":"b"}` {
		t.Errorf("log %d", len(e))
	}
	if err := NewManager().Start(p, m.ID); err == nil {
		t.Error("a used port must be an error")
	}
}

func TestSoapMockAndLongDelay(t *testing.T) {
	p, err := soapui.Import("../soapui/testdata/sample.xml", filepath.Join(t.TempDir(), "p"))
	if err != nil {
		t.Fatal(err)
	}
	m := p.Mocks[0]
	m.Port = freePort(t)
	g := NewManager()
	if err := g.Start(p, m.ID); err != nil {
		t.Fatal(err)
	}
	defer g.StopAll()
	u := fmt.Sprintf("http://127.0.0.1:%d/shop", m.Port)
	env := func(s string) string {
		return `<e:Envelope xmlns:e="http://schemas.xmlsoap.org/soap/envelope/"><e:Body>` + s + `</e:Body></e:Envelope>`
	}
	if s, b, _ := call(t, "POST", u, env(`<buy xmlns="urn:shop"><Id xmlns="">2</Id></buy>`), nil); s != 200 || b != "<b/>" {
		t.Errorf("default response: %d %q", s, b)
	}
	if s, b, _ := call(t, "POST", u, env(`<other/>`), nil); s != 500 || !strings.Contains(b, "Missing operation for soapAction [] and body element [{}other]") {
		t.Errorf("fault: %d %q", s, b)
	}
	s, b, _ := call(t, "GET", u+"?WSDL", "", nil)
	if s != 200 || !strings.Contains(b, `location="`+u+`"`) || !strings.Contains(b, `part=shop.xsd`) {
		t.Errorf("wsdl: %d %s", s, b)
	}
	if s, b, _ := call(t, "GET", u+"?WSDL&part=shop.xsd", "", nil); s != 200 || !strings.Contains(b, "buyResponse") {
		t.Errorf("xsd: %d %s", s, b)
	}
	// The endless delay must not answer, and must end when the mock stops.
	done := make(chan error, 1)
	go func() {
		_, err := http.Post(u, "text/xml", strings.NewReader(env(`<buy xmlns="urn:shop"><Id xmlns="">1</Id></buy>`)))
		done <- err
	}()
	select {
	case <-done:
		t.Error("it answered before the delay")
	case <-time.After(700 * time.Millisecond):
	}
	g.Stop(m.ID)
	select {
	case err := <-done:
		if err == nil {
			t.Error("expected a closed connection")
		}
	case <-time.After(3 * time.Second):
		t.Error("stopping the mock left the call open")
	}
	if err := g.Start(p, m.ID); err != nil {
		t.Errorf("restart: %v", err)
	}
}

func TestParallelCallsWhileEditing(t *testing.T) {
	p, m := restMock(t)
	addOp(t, m, &project.MockOperation{Name: "a", Method: "GET", Path: "/a"}, "", "r")
	g := NewManager()
	if err := g.Start(p, m.ID); err != nil {
		t.Fatal(err)
	}
	defer g.StopAll()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 40; k++ {
				res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/base/a", m.Port))
				if err != nil {
					t.Error(err)
					return
				}
				b, _ := io.ReadAll(res.Body)
				res.Body.Close()
				if res.StatusCode != 200 || !strings.HasPrefix(string(b), "r") {
					t.Errorf("%d %q", res.StatusCode, b)
				}
			}
		}()
	}
	for k := 0; k < 30; k++ {
		p.Mu.Lock()
		if err := m.SaveBody(m.Operations[0], m.Operations[0].Responses[0], fmt.Sprint("r", k)); err != nil {
			t.Error(err)
		}
		p.Mu.Unlock()
		time.Sleep(time.Millisecond)
	}
	wg.Wait()
}
