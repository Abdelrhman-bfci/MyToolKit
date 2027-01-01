// Package soapui reads SoapUI project files. It never writes them.
package soapui

import (
	"encoding/xml"
	"fmt"
	"html"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"mytoolkit/internal/groovy"
	"mytoolkit/internal/project"
	"mytoolkit/internal/wsdl"
)

type setting struct {
	ID    string `xml:"id,attr"`
	Value string `xml:",chardata"`
}

type xCreds struct {
	Username string `xml:"username"`
	Password string `xml:"password"`
	Domain   string `xml:"domain"`
	Selected string `xml:"selectedAuthProfile"`
	AuthType string `xml:"authType"`
}

type xWsa struct {
	MustUnderstand string `xml:"mustUnderstand,attr"`
	Action         string `xml:"action,attr"`
}

type xEntry struct {
	Key   string `xml:"key,attr"`
	Value string `xml:"value,attr"`
}

type xCall struct {
	Name        string    `xml:"name,attr"`
	MediaType   string    `xml:"mediaType,attr"`
	PostQuery   string    `xml:"postQueryString,attr"`
	UseWsa      string    `xml:"useWsAddressing,attr"`
	UseWsrm     string    `xml:"useWsReliableMessaging,attr"`
	Timeout     string    `xml:"timeout,attr"`
	SSLKeystore string    `xml:"sslKeystore,attr"`
	WssPwType   string    `xml:"wssPasswordType,attr"`
	OutgoingWss string    `xml:"outgoingWss,attr"`
	IncomingWss string    `xml:"incomingWss,attr"`
	Settings    []setting `xml:"settings>setting"`
	Encoding    string    `xml:"encoding"`
	Endpoint    string    `xml:"endpoint"`
	Request     string    `xml:"request"`
	Creds       xCreds    `xml:"credentials"`
	Params      []xEntry  `xml:"parameters>entry"`
	Attachments []xAny    `xml:"attachment"`
	OriginalURI string    `xml:"originalUri"`
}

type xAny struct {
	XMLName xml.Name
	Inner   string `xml:",innerxml"`
}

type xOp struct {
	Name    string  `xml:"name,attr"`
	Action  string  `xml:"action,attr"`
	Binding string  `xml:"bindingOperationName,attr"`
	Calls   []xCall `xml:"call"`
}

type xParam struct {
	Name    string `xml:"name"`
	Value   string `xml:"value"`
	Style   string `xml:"style"`
	Default string `xml:"default"`
}

type xMethod struct {
	Name     string   `xml:"name,attr"`
	Method   string   `xml:"method,attr"`
	Params   []xParam `xml:"parameters>parameter"`
	Requests []xCall  `xml:"request"`
}

type xResource struct {
	Name      string      `xml:"name,attr"`
	Path      string      `xml:"path,attr"`
	Params    []xParam    `xml:"parameters>parameter"`
	Methods   []xMethod   `xml:"method"`
	Resources []xResource `xml:"resource"`
}

type xPart struct {
	URL     string `xml:"url"`
	Content string `xml:"content"`
}

type xInterface struct {
	Type        string `xml:"type,attr"`
	Name        string `xml:"name,attr"`
	BindingName string `xml:"bindingName,attr"`
	SoapVersion string `xml:"soapVersion,attr"`
	Definition  string `xml:"definition,attr"`
	BasePath    string `xml:"basePath,attr"`
	Cache       struct {
		Root  string  `xml:"rootPart,attr"`
		Parts []xPart `xml:"part"`
	} `xml:"definitionCache"`
	Endpoints []string    `xml:"endpoints>endpoint"`
	Ops       []xOp       `xml:"operation"`
	Resources []xResource `xml:"resource"`
}

type xHeader struct {
	Name  string   `xml:"name"`
	Value []string `xml:"value"`
}

type xResponse struct {
	Name        string    `xml:"name,attr"`
	Status      string    `xml:"httpResponseStatus,attr"`
	MediaType   string    `xml:"mediaType,attr"`
	Encoding    string    `xml:"encoding,attr"`
	UseWsa      string    `xml:"useWsAddressing,attr"`
	OutgoingWss string    `xml:"outgoingWss,attr"`
	Settings    []setting `xml:"settings>setting"`
	Headers     []xHeader `xml:"header"`
	Content     *string   `xml:"responseContent"`
	Script      string    `xml:"script"`
	ReadScript  string    `xml:"readScript"`
	Attachments []xAny    `xml:"attachment"`
}

type xQuery struct {
	Disabled string `xml:"disabled,attr"`
	Name     string `xml:"name"`
	Query    string `xml:"query"`
	Match    string `xml:"match"`
	Response string `xml:"response"`
}

type xMockOp struct {
	Name        string      `xml:"name,attr"`
	Interface   string      `xml:"interface,attr"`
	Operation   string      `xml:"operation,attr"`
	Method      string      `xml:"method,attr"`
	Path        string      `xml:"resourcePath,attr"`
	Default     string      `xml:"defaultResponse"`
	Style       string      `xml:"dispatchStyle"`
	DispatchPth string      `xml:"dispatchPath"`
	Queries     []xQuery    `xml:"dispatchConfig>query"`
	Responses   []xResponse `xml:"response"`
}

type xProp struct {
	Name  string `xml:"name"`
	Value string `xml:"value"`
}

type xMock struct {
	Name         string    `xml:"name,attr"`
	Port         string    `xml:"port,attr"`
	Path         string    `xml:"path,attr"`
	Host         string    `xml:"host,attr"`
	HostOnly     string    `xml:"bindToHostOnly,attr"`
	Docroot      string    `xml:"docroot,attr"`
	IncomingWss  string    `xml:"incomingWss,attr"`
	OutgoingWss  string    `xml:"outgoingWss,attr"`
	Settings     []setting `xml:"settings>setting"`
	Props        []xProp   `xml:"properties>property"`
	StartScript  string    `xml:"startScript"`
	StopScript   string    `xml:"stopScript"`
	OnRequest    string    `xml:"onRequestScript"`
	AfterRequest string    `xml:"afterRequestScript"`
	FaultOp      string    `xml:"faultMockOperation"`
	Ops          []xMockOp `xml:"mockOperation"`
	Actions      []xMockOp `xml:"restMockAction"`
}

type xProject struct {
	XMLName      xml.Name
	Name         string       `xml:"name,attr"`
	Encrypted    string       `xml:"encryptedContent"`
	Interfaces   []xInterface `xml:"interface"`
	Suites       []xAny       `xml:"testSuite"`
	Mocks        []xMock      `xml:"mockService"`
	RestMocks    []xMock      `xml:"restMockService"`
	Props        []xProp      `xml:"properties>property"`
	Wss          xAny         `xml:"wssContainer"`
	OAuth1       xAny         `xml:"oAuth1ProfileContainer"`
	OAuth2       xAny         `xml:"oAuth2ProfileContainer"`
	DB           xAny         `xml:"databaseConnectionContainer"`
	Environments []xAny       `xml:"environment"`
	LoadScript   string       `xml:"afterLoadScript"`
	SaveScript   string       `xml:"beforeSaveScript"`
}

// SoapUI writes a carriage return as the two characters \r before a line end.
func text(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\\r\n", "\n")
}

var commentOnly = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)

func hasCode(s string) bool {
	return strings.TrimSpace(strings.ReplaceAll(commentOnly.ReplaceAllString(s, ""), `\r`, "")) != ""
}

type importer struct {
	p     *project.Project
	notes []string
	seen  map[string]bool
	// interface name -> its new id and parsed operations
	ifs map[string]*project.Interface
}

func (im *importer) note(f string, a ...any) {
	s := fmt.Sprintf(f, a...)
	if !im.seen[s] {
		im.seen[s] = true
		im.notes = append(im.notes, s)
	}
}

// Import copies the SoapUI file into a new project folder.
func Import(file, dir string) (*project.Project, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var x xProject
	if err := xml.Unmarshal(b, &x); err != nil {
		return nil, fmt.Errorf("%s is not a readable SoapUI project: %w", file, err)
	}
	if x.XMLName.Local != "soapui-project" {
		return nil, fmt.Errorf("%s is not a SoapUI project", file)
	}
	if x.Encrypted != "" {
		return nil, fmt.Errorf("this SoapUI project is encrypted; remove its password in SoapUI first")
	}
	p, err := project.Create(dir, x.Name)
	if err != nil {
		return nil, err
	}
	im := &importer{p: p, seen: map[string]bool{}, ifs: map[string]*project.Interface{}}
	for _, v := range x.Props {
		p.Properties = append(p.Properties, project.KV{Name: v.Name, Value: v.Value})
	}
	if n := len(x.Suites); n > 0 {
		im.note("%d test suite(s) were not imported", n)
	}
	for _, c := range []struct {
		n string
		v xAny
	}{{"WS-Security configurations", x.Wss}, {"OAuth 1 profiles", x.OAuth1}, {"OAuth 2 profiles", x.OAuth2}, {"Database connections", x.DB}} {
		if strings.TrimSpace(c.v.Inner) != "" {
			im.note("%s were not imported", c.n)
		}
	}
	if len(x.Environments) > 0 {
		im.note("%d SoapUI environment(s) were not imported", len(x.Environments))
	}
	if hasCode(x.LoadScript) || hasCode(x.SaveScript) {
		im.note("Project load/save scripts were not imported")
	}
	for _, i := range x.Interfaces {
		if err := im.iface(i); err != nil {
			return nil, fmt.Errorf("interface %s: %w", i.Name, err)
		}
	}
	for _, m := range x.Mocks {
		if err := im.mock(m, "soap"); err != nil {
			return nil, fmt.Errorf("mock %s: %w", m.Name, err)
		}
	}
	for _, m := range x.RestMocks {
		if err := im.mock(m, "rest"); err != nil {
			return nil, fmt.Errorf("mock %s: %w", m.Name, err)
		}
	}
	p.ImportNotes = im.notes
	return p, p.SaveMeta()
}

func soapVer(s string) string {
	if s == "1_2" {
		return "1.2"
	}
	return "1.1"
}

func (im *importer) iface(x xInterface) error {
	i := &project.Interface{Name: x.Name, Kind: "soap", Definition: x.Definition, Endpoints: x.Endpoints}
	if strings.Contains(x.Type, "RestService") || x.Type == "rest" {
		i.Kind = "rest"
	} else {
		i.SoapVersion = soapVer(x.SoapVersion)
	}
	var set *wsdl.Set
	var def *wsdl.Def
	if i.Kind == "soap" && len(x.Cache.Parts) > 0 {
		parts := map[string]string{}
		for _, p := range x.Cache.Parts {
			parts[p.URL] = text(p.Content)
		}
		var err error
		if set, err = wsdl.FromCache(x.Cache.Root, parts); err == nil {
			def, err = set.Parse()
			i.RootWSDL = set.Root
		}
		if err != nil {
			set, i.RootWSDL = nil, ""
			im.note("Interface %q: its saved WSDL could not be read (%v)", x.Name, err)
		}
	}
	for _, o := range x.Ops {
		op := project.Operation{Name: o.Name, SoapAction: o.Action}
		if def != nil {
			for _, b := range def.Bindings {
				if b.Name.String() != x.BindingName && x.BindingName != "" {
					continue
				}
				for _, w := range b.Operations {
					if w.Name == o.Name || w.Name == o.Binding {
						op.Input, op.Output = w.Input.String(), w.Output.String()
					}
				}
			}
		}
		i.Operations = append(i.Operations, op)
	}
	var rest func(rs []xResource, base string, up []xParam)
	type pending struct {
		r    *project.Request
		body string
	}
	var reqs []pending
	rest = func(rs []xResource, base string, up []xParam) {
		for _, r := range rs {
			path := strings.TrimRight(base, "/") + "/" + strings.TrimLeft(r.Path, "/")
			params := append(append([]xParam{}, up...), r.Params...)
			for _, m := range r.Methods {
				i.Operations = append(i.Operations, project.Operation{Name: m.Name, Method: m.Method, Path: path})
				ps := append(append([]xParam{}, params...), m.Params...)
				for _, c := range m.Requests {
					q := im.call(c, i, m.Name)
					q.Kind, q.Method, q.MediaType = "rest", m.Method, c.MediaType
					q.URL = strings.TrimRight(c.Endpoint, "/") + path
					vals := map[string]string{}
					for _, e := range c.Params {
						vals[e.Key] = e.Value
					}
					for _, p := range ps {
						v, ok := vals[p.Name]
						if !ok {
							v = p.Value
						}
						kv := project.KV{Name: p.Name, Value: v}
						switch p.Style {
						case "HEADER":
							q.Headers = append(q.Headers, kv)
						case "TEMPLATE":
							q.PathParams = append(q.PathParams, kv)
						case "QUERY", "":
							kv.Disabled = v == "" // SoapUI does not send empty parameters
							q.Query = append(q.Query, kv)
						default:
							im.note("Request %q: parameter %q of type %s was not imported", c.Name, p.Name, p.Style)
						}
					}
					if c.PostQuery == "true" {
						im.note("Request %q: \"post query string\" is not supported", c.Name)
					}
					body := text(c.Request)
					if q.Method == "GET" || q.Method == "HEAD" {
						q.MediaType = ""
					}
					reqs = append(reqs, pending{q, body})
				}
			}
			rest(r.Resources, path, params)
		}
	}
	rest(x.Resources, x.BasePath, nil)
	for _, o := range x.Ops {
		for _, c := range o.Calls {
			q := im.call(c, i, o.Name)
			q.Kind, q.Method, q.URL = "soap", "POST", c.Endpoint
			q.SoapVersion, q.SoapAction = i.SoapVersion, o.Action
			q.MediaType = "text/xml"
			reqs = append(reqs, pending{q, text(c.Request)})
		}
	}
	if err := im.p.AddInterface(i); err != nil {
		return err
	}
	im.ifs[i.Name] = i
	if set != nil {
		for n, t := range set.Files {
			if err := i.WriteWSDL(n, t); err != nil {
				return err
			}
		}
	}
	for _, r := range reqs {
		if err := im.p.AddRequest(i, r.r, r.body); err != nil {
			return err
		}
	}
	return nil
}

const (
	setHeaders  = "com.eviware.soapui.impl.wsdl.WsdlRequest@request-headers"
	setDelay    = "com.eviware.soapui.impl.wsdl.mock.WsdlMockResponse@response-delay"
	setEntitize = "com.eviware.soapui.settings.CommonSettings@entitizeProperties"
	setSA       = "com.eviware.soapui.impl.wsdl.mock.WsdlMockService@require-soap-action"
)

// harmless settings have no effect on what is sent.
var harmless = map[string]bool{
	"com.eviware.soapui.impl.wsdl.mock.WsdlMockResponse@disable-multipart-attachments": true,
	"com.eviware.soapui.impl.wsdl.mock.WsdlMockService@require-soap-version":           true,
}

func (im *importer) settings(where string, ss []setting, use func(id, v string) bool) {
	for _, s := range ss {
		v := strings.TrimSpace(s.Value)
		if use(s.ID, v) || harmless[s.ID] || v == "" || v == "false" || v == "0" {
			continue
		}
		im.note("%s: setting %s=%s was not imported", where, s.ID[strings.Index(s.ID, "@")+1:], v)
	}
}

func (im *importer) call(c xCall, i *project.Interface, op string) *project.Request {
	where := fmt.Sprintf("Request %q", c.Name)
	r := &project.Request{Name: c.Name, Operation: op}
	im.settings(where, c.Settings, func(id, v string) bool {
		if id != setHeaders {
			return false
		}
		var h struct {
			XMLName xml.Name
			xEntry           // a single header is stored without a parent
			E       []xEntry `xml:"entry"`
		}
		if err := xml.Unmarshal([]byte(v), &h); err != nil {
			im.note("%s: its headers could not be read", where)
			return true
		}
		if h.XMLName.Local == "entry" {
			h.E = append(h.E, h.xEntry)
		}
		for _, e := range h.E {
			r.Headers = append(r.Headers, project.KV{Name: e.Key, Value: e.Value})
		}
		return true
	})
	if ms, err := strconv.Atoi(c.Timeout); err == nil {
		r.TimeoutMs = ms
	}
	cr := c.Creds
	if cr.Username != "" || cr.Password != "" {
		r.Auth = project.Auth{Username: cr.Username, Password: cr.Password}
		switch {
		case c.WssPwType == "PasswordText":
			r.Auth.Type = "wsse-text"
		case strings.HasPrefix(c.WssPwType, "PasswordDigest"):
			r.Auth.Type = "wsse-digest"
		case strings.HasPrefix(cr.AuthType, "NTLM"), strings.HasPrefix(cr.AuthType, "SPNEGO"), cr.Domain != "":
			im.note("%s: %s sign-in is not supported", where, cr.AuthType)
		default:
			r.Auth.Type = "basic"
		}
	} else if a := cr.AuthType; a != "" && a != "No Authorization" && a != "Global HTTP Settings" && a != "Basic" && a != "Preemptive" {
		im.note("%s: %s sign-in is not supported", where, a)
	}
	if c.UseWsa == "true" {
		im.note("%s: WS-Addressing is not supported", where)
	}
	if c.UseWsrm == "true" {
		im.note("%s: WS-ReliableMessaging is not supported", where)
	}
	if c.OutgoingWss != "" || c.IncomingWss != "" {
		im.note("%s: its WS-Security configuration was not imported", where)
	}
	if c.SSLKeystore != "" {
		im.note("%s: choose its client certificate again (%s)", where, c.SSLKeystore)
	}
	if len(c.Attachments) > 0 {
		im.note("%s: %d attachment(s) were not imported", where, len(c.Attachments))
	}
	if e := c.Encoding; e != "" && !strings.EqualFold(e, "UTF-8") {
		im.note("%s: it is sent as UTF-8 instead of %s", where, e)
	}
	return r
}

func (im *importer) mock(x xMock, kind string) error {
	where := fmt.Sprintf("Mock %q", x.Name)
	m := &project.Mock{Name: x.Name, Kind: kind, Path: x.Path, Host: x.Host, LocalOnly: x.HostOnly == "true"}
	m.Port, _ = strconv.Atoi(x.Port)
	if m.Port < 1 || m.Port > 65535 {
		m.Port = 8088
		im.note("%s: its port %q is not valid; 8088 is used", where, x.Port)
	}
	im.settings(where, x.Settings, func(id, v string) bool {
		if id == setSA {
			m.RequireSA = v == "true"
			return true
		}
		return false
	})
	for n, s := range map[string]string{"start": x.StartScript, "stop": x.StopScript, "OnRequest": x.OnRequest, "AfterRequest": x.AfterRequest} {
		if hasCode(s) {
			im.note("%s: its %s script was not imported", where, n)
		}
	}
	if x.Docroot != "" {
		im.note("%s: its docroot folder is not supported", where)
	}
	if x.IncomingWss != "" || x.OutgoingWss != "" {
		im.note("%s: its WS-Security configuration was not imported", where)
	}
	if x.FaultOp != "" {
		im.note("%s: its fault operation %q is not supported", where, x.FaultOp)
	}
	if len(x.Props) > 0 {
		im.note("%s: its %d propertie(s) were added to the project properties", where, len(x.Props))
		for _, p := range x.Props {
			im.p.Properties = append(im.p.Properties, project.KV{Name: p.Name, Value: p.Value})
		}
	}
	if err := im.p.AddMock(m); err != nil {
		return err
	}
	for _, o := range append(append([]xMockOp{}, x.Ops...), x.Actions...) {
		if err := im.mockOp(m, o, where); err != nil {
			return err
		}
	}
	return im.p.SaveMock(m)
}

func (im *importer) mockOp(m *project.Mock, x xMockOp, where string) error {
	where += fmt.Sprintf(", operation %q", x.Name)
	o := &project.MockOperation{Name: x.Name, Method: x.Method, Path: x.Path, Dispatch: strings.TrimSpace(x.Style), DefaultResponse: x.Default}
	if m.Kind == "soap" {
		if i := im.ifs[x.Interface]; i != nil {
			o.InterfaceID, m.InterfaceID = i.ID, i.ID
			for _, w := range i.Operations {
				if w.Name == x.Operation {
					o.SoapAction, o.Input = w.SoapAction, w.Input
				}
			}
		} else {
			im.note("%s: its interface %q is not in the project", where, x.Interface)
		}
	}
	script := ""
	switch o.Dispatch {
	case "SCRIPT":
		script = text(x.DispatchPth)
		for _, e := range groovy.Check(script) {
			im.note("%s: script %v", where, e)
		}
	case "XPATH":
		o.XPath = strings.TrimSpace(text(x.DispatchPth))
	case "QUERY_MATCH", "SEQUENCE", "RANDOM":
	default:
		im.note("%s: dispatch %q is not supported; SEQUENCE is used", where, o.Dispatch)
		o.Dispatch = "SEQUENCE"
	}
	if o.Dispatch != "SCRIPT" && o.Dispatch != "XPATH" && hasCode(x.DispatchPth) {
		script = text(x.DispatchPth) // kept, but not used until SCRIPT is chosen
	}
	for _, q := range x.Queries {
		o.Rules = append(o.Rules, project.Rule{Name: q.Name, Query: text(q.Query), Value: q.Match, Response: q.Response, Disabled: q.Disabled == "true"})
	}
	if err := m.AddOp(o, script); err != nil {
		return err
	}
	for _, r := range x.Responses {
		rw := fmt.Sprintf("%s, response %q", where, r.Name)
		n := &project.MockResponse{Name: r.Name, MediaType: r.MediaType, Encoding: r.Encoding}
		n.Status, _ = strconv.Atoi(r.Status)
		im.settings(rw, r.Settings, func(id, v string) bool {
			switch id {
			case setDelay:
				d, err := strconv.ParseInt(v, 10, 64)
				if err != nil && strings.Trim(v, "0123456789") == "" && v != "" {
					d, err = 1<<62, nil // longer than any wait
				}
				if err != nil {
					im.note("%s: its delay %q is not a number", rw, v)
				}
				n.DelayMs = d
				return true
			case setEntitize:
				n.Entitize = v == "true"
				return true
			}
			return false
		})
		for _, h := range r.Headers {
			for _, v := range h.Value {
				n.Headers = append(n.Headers, project.KV{Name: h.Name, Value: v})
			}
		}
		if hasCode(r.Script) || hasCode(r.ReadScript) {
			im.note("%s: its script was not imported", rw)
		}
		if r.UseWsa == "true" {
			im.note("%s: WS-Addressing headers are not added", rw)
		}
		if r.OutgoingWss != "" {
			im.note("%s: its WS-Security configuration was not imported", rw)
		}
		if len(r.Attachments) > 0 {
			im.note("%s: %d attachment(s) were not imported", rw, len(r.Attachments))
		}
		body := ""
		if r.Content != nil {
			body = text(*r.Content)
		}
		if err := m.AddResponse(o, n, body); err != nil {
			return err
		}
	}
	return nil
}

// Workspace lists the projects of a SoapUI workspace file.
func Workspace(file string) ([]string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var w struct {
		P []string `xml:"project"`
	}
	if err := xml.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for _, p := range w.P {
		p = html.UnescapeString(strings.TrimSpace(p))
		if !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}
