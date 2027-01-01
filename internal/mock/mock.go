// Package mock runs SOAP and REST mock services from a project.
package mock

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"mytoolkit/internal/groovy"
	"mytoolkit/internal/project"
	"mytoolkit/internal/wsdl"
	"mytoolkit/internal/xmlx"
)

const (
	keepEntries   = 300
	keepBody      = 256 << 10
	maxRequest    = 50 << 20
	scriptTimeout = 30 * time.Second
)

// Entry is one handled request.
type Entry struct {
	ID        int64        `json:"id"`
	Time      time.Time    `json:"time"`
	MockID    string       `json:"mockId"`
	Mock      string       `json:"mock"`
	OpID      string       `json:"opId"`
	Operation string       `json:"operation"`
	Response  string       `json:"response"`
	Method    string       `json:"method"`
	URL       string       `json:"url"`
	From      string       `json:"from"`
	Status    int          `json:"status"`
	Ms        int64        `json:"ms"`
	Error     string       `json:"error,omitempty"`
	Notes     []string     `json:"notes,omitempty"`
	Headers   []project.KV `json:"headers,omitempty"`
	Body      string       `json:"body,omitempty"`
	Reply     string       `json:"reply,omitempty"`
}

func (e Entry) summary() Entry {
	e.Headers, e.Body, e.Reply = nil, "", ""
	return e
}

type server struct {
	p      *project.Project
	id     string
	http   *http.Server
	cancel context.CancelFunc
	mu     sync.Mutex
	next   map[string]int
	defs   map[string]*wsdl.Set
}

// Manager runs any number of mocks and keeps their log.
type Manager struct {
	mu      sync.Mutex
	run     map[string]*server
	log     []*Entry
	seq     int64
	OnEntry func(Entry) // summary only; may be nil
}

func NewManager() *Manager { return &Manager{run: map[string]*server{}} }

func (g *Manager) Running() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := []string{}
	for id := range g.run {
		out = append(out, id)
	}
	return out
}

// Start opens the port. It returns an error when the port is in use.
func (g *Manager) Start(p *project.Project, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run[id] != nil {
		return nil
	}
	p.Mu.RLock()
	m := p.FindMock(id)
	if m == nil {
		p.Mu.RUnlock()
		return errors.New("mock not found")
	}
	host := ""
	if m.LocalOnly {
		if host = m.Host; host == "" {
			host = "localhost"
		}
	}
	addr := net.JoinHostPort(host, strconv.Itoa(m.Port))
	port := m.Port
	p.Mu.RUnlock()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		for _, s := range g.run {
			s.p.Mu.RLock()
			o := s.p.FindMock(s.id)
			same := o != nil && o.Port == port
			name := ""
			if o != nil {
				name = o.Name
			}
			s.p.Mu.RUnlock()
			if same {
				return fmt.Errorf("port %d is already used by the mock %q", port, name)
			}
		}
		return fmt.Errorf("cannot open port %d: %w", port, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &server{p: p, id: id, cancel: cancel, next: map[string]int{}, defs: map[string]*wsdl.Set{}}
	s.http = &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { g.serve(s, w, r) }),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 30 * time.Second,
	}
	g.run[id] = s
	go func() {
		_ = s.http.Serve(ln)
		g.mu.Lock()
		if g.run[id] == s {
			delete(g.run, id)
		}
		g.mu.Unlock()
	}()
	return nil
}

func (g *Manager) Stop(id string) {
	g.mu.Lock()
	s := g.run[id]
	delete(g.run, id)
	g.mu.Unlock()
	if s != nil {
		s.cancel()
		_ = s.http.Close()
	}
}

func (g *Manager) StopAll() {
	for _, id := range g.Running() {
		g.Stop(id)
	}
}

func (g *Manager) Log() []Entry {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]Entry, len(g.log))
	for i, e := range g.log {
		out[i] = e.summary()
	}
	return out
}

func (g *Manager) Entry(id int64) *Entry {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, e := range g.log {
		if e.ID == id {
			c := *e
			return &c
		}
	}
	return nil
}

func (g *Manager) ClearLog() {
	g.mu.Lock()
	g.log = nil
	g.mu.Unlock()
}

func short(s string) string {
	if len(s) > keepBody {
		return strings.ToValidUTF8(s[:keepBody], "") + "\n... (shortened in the log)"
	}
	return s
}

func (g *Manager) add(e *Entry, start time.Time) {
	e.Ms = time.Since(start).Milliseconds()
	e.Body, e.Reply = short(e.Body), short(e.Reply)
	g.mu.Lock()
	g.seq++
	e.ID = g.seq
	g.log = append(g.log, e)
	if len(g.log) > keepEntries {
		g.log = append([]*Entry(nil), g.log[len(g.log)-keepEntries:]...)
	}
	f, sum := g.OnEntry, e.summary()
	g.mu.Unlock()
	if f != nil {
		f(sum)
	}
}

// answer is what will be sent back.
type answer struct {
	status  int
	ctype   string
	headers []project.KV
	body    string
	delay   time.Duration
}

func cleanPath(p string) string { return "/" + strings.Trim(p, "/") }

func (g *Manager) serve(s *server, w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	e := &Entry{Time: start, MockID: s.id, Method: r.Method, URL: r.URL.RequestURI(), From: r.RemoteAddr}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err != nil {
		http.Error(w, "cannot read the request", http.StatusBadRequest)
		return
	}
	e.Body = string(b)
	for k, vs := range r.Header {
		for _, v := range vs {
			e.Headers = append(e.Headers, project.KV{Name: k, Value: v})
		}
	}
	a := func() (a *answer) {
		defer func() { // a bug in one request must not stop the mock
			if x := recover(); x != nil {
				e.Error = fmt.Sprintf("internal error: %v", x)
				a = &answer{status: 500, ctype: "text/plain;charset=UTF-8", body: e.Error}
			}
		}()
		return s.handle(r, string(b), e)
	}()
	e.Status, e.Reply = a.status, a.body
	if a.delay > 0 {
		t := time.NewTimer(a.delay)
		select {
		case <-t.C:
		case <-r.Context().Done():
			t.Stop()
			e.Notes = append(e.Notes, "the caller left, or the mock was stopped, before the delay ended")
			g.add(e, start)
			// Returning here would send an empty 200; this drops the connection.
			panic(http.ErrAbortHandler)
		}
	}
	for _, h := range a.headers {
		if !h.Disabled && h.Name != "" {
			w.Header().Add(h.Name, h.Value)
		}
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header()["Content-Type"] = nil
		if a.ctype != "" {
			w.Header().Set("Content-Type", a.ctype)
		}
	}
	w.Header().Del("Content-Length") // always computed from the real body
	w.WriteHeader(a.status)
	if r.Method != "HEAD" && a.status != 204 && a.status != 304 {
		_, _ = io.WriteString(w, a.body)
	}
	g.add(e, start)
}

func fault(ver, msg string) *answer {
	msg = html.EscapeString(msg)
	if ver == "1.2" {
		return &answer{status: 500, ctype: "application/soap+xml;charset=UTF-8", body: `<soapenv:Envelope xmlns:soapenv="` + wsdl.Env12 + `"><soapenv:Body><soapenv:Fault><soapenv:Code><soapenv:Value>soapenv:Receiver</soapenv:Value></soapenv:Code><soapenv:Reason><soapenv:Text xml:lang="en">` + msg + `</soapenv:Text></soapenv:Reason></soapenv:Fault></soapenv:Body></soapenv:Envelope>`}
	}
	return &answer{status: 500, ctype: "text/xml;charset=UTF-8", body: `<soapenv:Envelope xmlns:soapenv="` + wsdl.Env11 + `"><soapenv:Body><soapenv:Fault><faultcode>Server</faultcode><faultstring>` + msg + `</faultstring></soapenv:Fault></soapenv:Body></soapenv:Envelope>`}
}

func (s *server) handle(r *http.Request, body string, e *Entry) *answer {
	s.p.Mu.RLock()
	m := s.p.FindMock(s.id)
	if m == nil {
		s.p.Mu.RUnlock()
		e.Error = "this mock was deleted"
		return &answer{status: 404, body: e.Error}
	}
	mc := *m
	ops := make([]*project.MockOperation, len(m.Operations))
	for i, o := range m.Operations {
		c := *o
		c.Responses = append([]*project.MockResponse(nil), o.Responses...)
		c.Rules = append([]project.Rule(nil), o.Rules...)
		for j, x := range c.Responses {
			y := *x
			c.Responses[j] = &y
		}
		ops[i] = &c
	}
	mc.Operations = ops
	s.p.Mu.RUnlock()
	e.Mock = mc.Name
	bad := func(msg string) *answer {
		e.Error = msg
		if mc.Kind == "soap" {
			return fault(soapVersion(r, body), msg)
		}
		return &answer{status: 500, ctype: "text/plain;charset=UTF-8", body: msg}
	}
	var op *project.MockOperation
	if mc.Kind == "soap" {
		if a := s.wsdl(&mc, r, e); a != nil {
			return a
		}
		if base := cleanPath(mc.Path); base != "/" && cleanPath(r.URL.Path) != base {
			e.Error = "no mock at this path; the path is " + mc.Path
			return &answer{status: 404, ctype: "text/plain;charset=UTF-8", body: e.Error}
		}
		var msg string
		if op, msg = findSoap(&mc, r, body); op == nil {
			return bad(msg)
		}
	} else {
		var code int
		if op, code = findRest(&mc, r); op == nil {
			e.Error = "no action for " + r.Method + " " + r.URL.Path
			return &answer{status: code, ctype: "text/plain;charset=UTF-8", body: e.Error}
		}
	}
	e.OpID, e.Operation = op.ID, op.Name
	if len(op.Responses) == 0 {
		return bad("this operation has no responses")
	}
	rc := s.newRun(&mc, op, r, body, e)
	res, err := rc.choose()
	if err != nil {
		return bad(err.Error())
	}
	e.Response = res.Name
	text, err := mc.Body(op, res)
	if err != nil {
		return bad(err.Error())
	}
	a := &answer{status: res.Status, ctype: res.MediaType}
	if a.status < 200 || a.status > 999 {
		a.status = 200
	}
	if a.body, err = rc.expand(text, res.Entitize); err != nil {
		return bad(err.Error())
	}
	for _, h := range res.Headers {
		if h.Disabled {
			continue
		}
		v, err := rc.expand(h.Value, false)
		if err != nil {
			return bad(err.Error())
		}
		a.headers = append(a.headers, project.KV{Name: h.Name, Value: v})
	}
	if mc.Kind == "soap" {
		a.ctype = "text/xml; charset=utf-8"
		if strings.Contains(a.body, wsdl.Env12) {
			a.ctype = "application/soap+xml; charset=utf-8"
		}
	} else if a.ctype != "" && !strings.Contains(a.ctype, "charset") && !strings.HasPrefix(a.ctype, "image/") {
		a.ctype += ";charset=UTF-8"
	}
	if res.DelayMs > 0 {
		a.delay = time.Duration(min(res.DelayMs, math.MaxInt64/int64(time.Millisecond))) * time.Millisecond
	}
	return a
}

func soapVersion(r *http.Request, body string) string {
	if strings.Contains(r.Header.Get("Content-Type"), "application/soap+xml") || strings.Contains(body, wsdl.Env12) {
		return "1.2"
	}
	return "1.1"
}

func (s *server) wsdl(m *project.Mock, r *http.Request, e *Entry) *answer {
	q := strings.ToLower(r.URL.RawQuery)
	if r.Method != "GET" || q != "wsdl" && !strings.HasPrefix(q, "wsdl&") {
		return nil
	}
	e.Operation = "WSDL"
	s.p.Mu.RLock()
	i := s.p.FindInterface(m.InterfaceID)
	var dir, root string
	if i != nil {
		dir, root = i.WSDLDir(), i.RootWSDL
	}
	s.p.Mu.RUnlock()
	if root == "" {
		e.Error = "this mock has no WSDL"
		return &answer{status: 404, ctype: "text/plain;charset=UTF-8", body: e.Error}
	}
	s.mu.Lock()
	set := s.defs[dir]
	s.mu.Unlock()
	if set == nil {
		var err error
		if set, err = wsdl.ReadDir(dir, root); err != nil {
			e.Error = err.Error()
			return &answer{status: 500, ctype: "text/plain;charset=UTF-8", body: e.Error}
		}
		s.mu.Lock()
		s.defs[dir] = set
		s.mu.Unlock()
	}
	part := ""
	for k, v := range r.URL.Query() {
		if strings.EqualFold(k, "part") {
			part = v[0]
		}
	}
	t, ok := set.Serve(part, "http://"+r.Host+r.URL.Path)
	if !ok {
		e.Error = "unknown WSDL part"
		return &answer{status: 404, ctype: "text/plain;charset=UTF-8", body: e.Error}
	}
	return &answer{status: 200, ctype: "text/xml;charset=UTF-8", body: t}
}

func findSoap(m *project.Mock, r *http.Request, body string) (*project.MockOperation, string) {
	action := strings.Trim(r.Header.Get("SOAPAction"), `" `)
	if ct := r.Header.Get("Content-Type"); action == "" && strings.Contains(ct, "action=") {
		_, a, _ := strings.Cut(ct, "action=")
		action = strings.Trim(strings.SplitN(a, ";", 2)[0], `" `)
	}
	doc, err := xmlx.Parse(body)
	if err != nil {
		return nil, "the request is not valid XML: " + err.Error()
	}
	el := doc.FirstBodyElement()
	name := ""
	if el != nil {
		name = xmlx.QName(el)
	}
	for _, o := range m.Operations {
		if name != "" && o.Input == name && (!m.RequireSA || o.SoapAction == action) {
			return o, ""
		}
	}
	if !m.RequireSA {
		for _, o := range m.Operations { // the WSDL may be missing
			if el != nil && o.Input == "" && o.Name == el.Data || action != "" && o.SoapAction == action && o.Input == "" {
				return o, ""
			}
		}
	}
	return nil, fmt.Sprintf("Missing operation for soapAction [%s] and body element [%s] with SOAP Version [SOAP %s]", action, name, soapVersion(r, body))
}

// matchPath compares a path with a pattern that may contain {name} parts.
func matchPath(pat, path string) (map[string]string, bool) {
	a, b := strings.Split(strings.Trim(pat, "/"), "/"), strings.Split(strings.Trim(path, "/"), "/")
	if len(a) != len(b) {
		return nil, false
	}
	out := map[string]string{}
	for i := range a {
		if strings.HasPrefix(a[i], "{") && strings.HasSuffix(a[i], "}") && b[i] != "" {
			out[a[i][1:len(a[i])-1]] = b[i]
		} else if a[i] != b[i] {
			return nil, false
		}
	}
	return out, true
}

func findRest(m *project.Mock, r *http.Request) (*project.MockOperation, int) {
	base := cleanPath(m.Path)
	path := r.URL.Path
	if base != "/" {
		if !strings.HasPrefix(path, base) {
			return nil, 404
		}
		path = path[len(base):]
	}
	code := 404
	var templ, parent *project.MockOperation
	for _, o := range m.Operations {
		pat := cleanPath(o.Path)
		_, ok := matchPath(pat, path)
		verb := strings.EqualFold(o.Method, r.Method)
		if ok && !verb {
			code = 405
		}
		if !verb {
			continue
		}
		if pat == cleanPath(path) {
			return o, 200
		}
		if ok && templ == nil {
			templ = o
		}
		// SoapUI also accepts longer paths below an action.
		if strings.HasPrefix(cleanPath(path), pat) && (parent == nil || len(pat) > len(cleanPath(parent.Path))) {
			parent = o
		}
	}
	if templ != nil {
		return templ, 200
	}
	if parent != nil {
		return parent, 200
	}
	return nil, code
}

// ---- choosing the response

type run struct {
	s     *server
	m     *project.Mock
	op    *project.MockOperation
	r     *http.Request
	body  string
	e     *Entry
	props map[string]any
	vars  map[string]any
}

func (s *server) lookup(n string) (string, bool) {
	s.p.Mu.RLock()
	defer s.p.Mu.RUnlock()
	return s.p.Lookup(n)
}

func (s *server) newRun(m *project.Mock, op *project.MockOperation, r *http.Request, body string, e *Entry) *run {
	c := &run{s: s, m: m, op: op, r: r, body: body, e: e, props: map[string]any{}}
	type fn = func([]any) any
	ctx := &groovy.Host{Name: "requestContext", Open: true, Props: c.props}
	ctx.Funcs = map[string]fn{"expand": func(a []any) any {
		if len(a) != 1 {
			return nil
		}
		t, err := c.expand(groovy.String(a[0]), false)
		if err != nil {
			panic(&groovy.Error{Msg: err.Error()})
		}
		return t
	}}
	one := func(v any) fn { return func([]any) any { return v } }
	heads := groovy.NewMap()
	for k, vs := range r.Header {
		l := &groovy.List{}
		for _, v := range vs {
			l.Xs = append(l.Xs, v)
		}
		heads.Put(k, l)
	}
	if r.Host != "" {
		heads.Put("Host", &groovy.List{Xs: []any{r.Host}})
	}
	hget := func(a []any) any {
		if len(a) == 1 {
			if v, ok := heads.Get(http.CanonicalHeaderKey(groovy.String(a[0]))); ok {
				return v
			}
		}
		return nil
	}
	headHost := &groovy.Host{Name: "requestHeaders", Funcs: map[string]fn{"get": hget, "keySet": func([]any) any {
		l := &groovy.List{}
		for k := range r.Header {
			l.Xs = append(l.Xs, k)
		}
		return l
	}, "containsKey": func(a []any) any { return hget(a) != nil }},
		Index: func(k any) any { return hget([]any{k}) }, Str: func() string { return groovy.String(heads) }}
	var query any
	if r.URL.RawQuery != "" {
		query = r.URL.RawQuery
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	httpReq := &groovy.Host{Name: "request", Funcs: map[string]fn{
		"getQueryString": one(query), "getMethod": one(r.Method), "getRequestURI": one(r.URL.EscapedPath()),
		"getPathInfo": one(r.URL.Path), "getContentType": one(r.Header.Get("Content-Type")), "getRemoteAddr": one(ip),
		"getHeader": func(a []any) any {
			if len(a) == 1 {
				if vs := r.Header.Values(groovy.String(a[0])); len(vs) > 0 {
					return vs[0]
				}
			}
			return nil
		},
		"getParameter": func(a []any) any {
			q := r.URL.Query()
			if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
				if f, err := url.ParseQuery(body); err == nil {
					for k, v := range f {
						q[k] = append(q[k], v...)
					}
				}
			}
			if len(a) == 1 {
				if vs, ok := q[groovy.String(a[0])]; ok {
					return vs[0]
				}
			}
			return nil
		},
	}}
	mreq := &groovy.Host{Name: "mockRequest", Funcs: map[string]fn{
		"getRequestContent": one(body), "getRequestHeaders": one(headHost), "getPath": one(r.URL.Path), "getMethod": one(r.Method),
		"getRequest": one(httpReq), "getHttpRequest": one(httpReq), "getContext": one(ctx),
	}}
	log := &groovy.Host{Name: "log", Funcs: map[string]fn{}}
	for _, l := range []string{"info", "debug", "warn", "error", "trace"} {
		log.Funcs[l] = func(a []any) any {
			if len(a) > 0 && len(e.Notes) < 200 {
				e.Notes = append(e.Notes, l+": "+groovy.String(a[0]))
			}
			return nil
		}
	}
	propOf := func(a []any) any {
		if len(a) == 1 {
			if v, ok := s.lookup(groovy.String(a[0])); ok {
				return v
			}
		}
		return nil
	}
	proj := &groovy.Host{Name: "project", Funcs: map[string]fn{"getPropertyValue": propOf}}
	svc := &groovy.Host{Name: "mockService", Props: map[string]any{"name": m.Name, "port": int32(m.Port), "path": m.Path}, Funcs: map[string]fn{"getPropertyValue": propOf, "getProject": one(proj)}}
	mop := &groovy.Host{Name: "mockOperation", Props: map[string]any{"name": op.Name}, Funcs: map[string]fn{"getMockService": one(svc)}}
	runner := &groovy.Host{Name: "mockRunner", Funcs: map[string]fn{"getMockService": one(svc)}}
	c.vars = map[string]any{"context": ctx, "requestContext": ctx, "mockRequest": mreq, "mockOperation": mop, "mockRunner": runner, "log": log}
	return c
}

func (c *run) expand(text string, entitize bool) (string, error) {
	ctx, cancel := context.WithTimeout(c.r.Context(), scriptTimeout)
	defer cancel()
	x := groovy.Expander{Ctx: ctx, Vars: c.vars, Lookup: func(n string) (any, bool) {
		if v, ok := c.props[n]; ok {
			return v, true
		}
		return c.s.lookup(n)
	}, Missing: func(n string) {
		msg := "${" + n + "} has no value"
		for _, o := range c.e.Notes {
			if o == msg {
				return
			}
		}
		c.e.Notes = append(c.e.Notes, msg)
	}}
	if entitize {
		x.Escape = html.EscapeString
	}
	return x.Expand(text)
}

// fallback is used when the chosen name does not exist.
func (c *run) fallback(why string) (*project.MockResponse, error) {
	if r := c.op.FindResponse(c.op.DefaultResponse); c.op.DefaultResponse != "" && r != nil {
		c.e.Notes = append(c.e.Notes, why+"; the default response is used")
		return r, nil
	}
	return nil, errors.New(why + ", and there is no default response")
}

func (c *run) choose() (*project.MockResponse, error) {
	rs := c.op.Responses
	switch c.op.Dispatch {
	case "RANDOM":
		return rs[rand.IntN(len(rs))], nil
	case "SCRIPT":
		src, err := c.m.Script(c.op)
		if err != nil {
			return nil, err
		}
		p, err := groovy.Parse(src)
		if err != nil {
			return nil, fmt.Errorf("script error, %w", err)
		}
		ctx, cancel := context.WithTimeout(c.r.Context(), scriptTimeout)
		defer cancel()
		vars := map[string]any{}
		for k, v := range c.vars {
			vars[k] = v
		}
		v, err := p.Run(ctx, vars)
		if err != nil {
			return nil, fmt.Errorf("script error, %w", err)
		}
		if v == nil {
			return c.fallback("the script did not return a response name")
		}
		if r := c.op.FindResponse(groovy.String(v)); r != nil {
			return r, nil
		}
		return c.fallback(fmt.Sprintf("the script returned %q, which is not a response", groovy.String(v)))
	case "XPATH", "QUERY_MATCH":
		doc, err := xmlx.Parse(c.body)
		if err != nil {
			return nil, fmt.Errorf("the request is not valid XML: %w", err)
		}
		first := func(q string) (string, bool, error) {
			q, err := c.expand(q, false)
			if err != nil {
				return "", false, err
			}
			vs, err := doc.Values(q, nil)
			if err != nil || len(vs) == 0 || vs[0] == nil {
				return "", false, err
			}
			return *vs[0], true, nil
		}
		if c.op.Dispatch == "XPATH" {
			v, ok, err := first(c.op.XPath)
			if err != nil {
				return nil, err
			}
			if ok {
				if r := c.op.FindResponse(v); r != nil {
					return r, nil
				}
			}
			return c.fallback(fmt.Sprintf("the XPath gave %q, which is not a response", v))
		}
		for _, q := range c.op.Rules {
			if q.Disabled {
				continue
			}
			v, ok, err := first(q.Query)
			if err != nil {
				return nil, fmt.Errorf("rule %q: %w", q.Name, err)
			}
			want, err := c.expand(q.Value, false)
			if err != nil {
				return nil, err
			}
			if ok && v == want {
				if r := c.op.FindResponse(q.Response); r != nil {
					return r, nil
				}
				return c.fallback(fmt.Sprintf("rule %q points to %q, which is not a response", q.Name, q.Response))
			}
		}
		return c.fallback("no rule matches the request")
	}
	c.s.mu.Lock()
	n := c.s.next[c.op.ID]
	c.s.next[c.op.ID] = n + 1
	c.s.mu.Unlock()
	return rs[n%len(rs)], nil
}
