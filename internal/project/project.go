// Package project holds the MyToolKit project model and its on-disk format:
// a folder with small JSON files, and every body in a file of its own.
package project

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"mytoolkit/internal/secrets"
)

type KV struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Disabled bool   `json:"disabled,omitempty"`
}

type Environment struct {
	Name string `json:"name"`
	Vars []KV   `json:"vars"`
}

type Auth struct {
	Type     string `json:"type,omitempty"` // "", "basic", "wsse-text", "wsse-digest"
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type Request struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	InterfaceID  string `json:"interfaceId,omitempty"`
	Operation    string `json:"operation,omitempty"`
	Kind         string `json:"kind"` // soap or rest
	Method       string `json:"method"`
	URL          string `json:"url"`
	SoapVersion  string `json:"soapVersion,omitempty"` // 1.1 or 1.2
	SoapAction   string `json:"soapAction,omitempty"`
	MediaType    string `json:"mediaType,omitempty"`
	Query        []KV   `json:"query,omitempty"`
	PathParams   []KV   `json:"pathParams,omitempty"`
	Headers      []KV   `json:"headers,omitempty"`
	Auth         Auth   `json:"auth"`
	SkipTLS      bool   `json:"skipTls,omitempty"`
	ClientCert   string `json:"clientCert,omitempty"`   // PEM file
	ClientKey    string `json:"clientKey,omitempty"`    // PEM file
	CertPassword string `json:"certPassword,omitempty"` // for .p12 and .pfx
	Proxy        string `json:"proxy,omitempty"`
	TimeoutMs    int    `json:"timeoutMs,omitempty"`
	BodyFile     string `json:"bodyFile"`

	dir string
}

type Operation struct {
	Name       string `json:"name"`
	SoapAction string `json:"soapAction"`
	Input      string `json:"input,omitempty"`  // {ns}local of the first body element
	Output     string `json:"output,omitempty"` // {ns}local
	Method     string `json:"method,omitempty"` // REST
	Path       string `json:"path,omitempty"`   // REST
}

type Interface struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Kind        string      `json:"kind"`
	SoapVersion string      `json:"soapVersion,omitempty"`
	Definition  string      `json:"definition,omitempty"`
	RootWSDL    string      `json:"rootWsdl,omitempty"` // file name in wsdl/
	Endpoints   []string    `json:"endpoints"`
	Operations  []Operation `json:"operations"`

	Requests []*Request `json:"-"`
	dir      string
}

type MockResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    int    `json:"status"`
	MediaType string `json:"mediaType,omitempty"`
	Encoding  string `json:"encoding,omitempty"`
	Headers   []KV   `json:"headers,omitempty"`
	DelayMs   int64  `json:"delayMs,omitempty"`
	// Entitize escapes placeholder values so they are valid XML text.
	Entitize bool   `json:"entitize,omitempty"`
	BodyFile string `json:"bodyFile"`
}

// Rule is one QUERY_MATCH entry: when Query evaluates to Value, use Response.
type Rule struct {
	Name     string `json:"name"`
	Query    string `json:"query"`
	Value    string `json:"value"`
	Response string `json:"response"`
	Disabled bool   `json:"disabled,omitempty"`
}

type MockOperation struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Method          string          `json:"method,omitempty"` // REST
	Path            string          `json:"path,omitempty"`   // REST
	InterfaceID     string          `json:"interfaceId,omitempty"`
	SoapAction      string          `json:"soapAction,omitempty"`
	Input           string          `json:"input,omitempty"`
	Dispatch        string          `json:"dispatch"` // SEQUENCE RANDOM QUERY_MATCH XPATH SCRIPT
	XPath           string          `json:"xpath,omitempty"`
	Rules           []Rule          `json:"rules,omitempty"`
	DefaultResponse string          `json:"defaultResponse,omitempty"`
	ScriptFile      string          `json:"scriptFile"`
	Responses       []*MockResponse `json:"responses"`
	Dir             string          `json:"dir"`
}

type Mock struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Kind        string           `json:"kind"`
	Port        int              `json:"port"`
	Path        string           `json:"path"`
	Host        string           `json:"host,omitempty"`
	LocalOnly   bool             `json:"localOnly,omitempty"`
	RequireSA   bool             `json:"requireSoapAction,omitempty"`
	InterfaceID string           `json:"interfaceId,omitempty"`
	Operations  []*MockOperation `json:"operations"`

	dir string
}

type Project struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Properties   []KV          `json:"properties"`
	Environments []Environment `json:"environments"`
	ActiveEnv    string        `json:"activeEnv,omitempty"`
	// ImportNotes lists what the SoapUI import could not carry over.
	ImportNotes []string `json:"importNotes,omitempty"`

	Interfaces []*Interface `json:"-"`
	Mocks      []*Mock      `json:"-"`
	Dir        string       `json:"-"`

	// Mu guards the whole project: the UI edits it while mocks read it.
	Mu sync.RWMutex `json:"-"`
}

func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var badChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\..*)?$`)

// Slug makes a name safe as a Windows file name.
func Slug(s string) string {
	s = strings.Trim(badChars.ReplaceAllString(s, "_"), " .")
	if r := []rune(s); len(r) > 60 {
		s = strings.TrimRight(string(r[:60]), " .")
	}
	if s == "" || reserved.MatchString(s) {
		s = "_" + s
	}
	return s
}

// freeName returns base+ext, with a number added when that name is taken.
func freeName(dir, base, ext string, also ...string) string {
	for i := 1; ; i++ {
		n := base
		if i > 1 {
			n = fmt.Sprintf("%s-%d", base, i)
		}
		taken := false
		for _, e := range append([]string{ext}, also...) {
			if _, err := os.Lstat(filepath.Join(dir, n+e)); err == nil {
				taken = true
			}
		}
		if !taken {
			return n + ext
		}
	}
}

// whileLocked repeats f while Windows says that another program, often the virus
// scanner, holds the file. After about a second it gives the real error.
func whileLocked(f func() error) error {
	err := f()
	for wait := 2 * time.Millisecond; err != nil && wait < 600*time.Millisecond; wait *= 2 {
		var code syscall.Errno
		// 5 access denied, 32 sharing violation, 33 lock violation
		if !errors.As(err, &code) || (code != 5 && code != 32 && code != 33) {
			return err
		}
		time.Sleep(wait)
		err = f()
	}
	return err
}

func readFile(path string) (b []byte, err error) {
	err = whileLocked(func() error { b, err = os.ReadFile(path); return err })
	return b, err
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = whileLocked(func() error { return os.Rename(tmp, path) })
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func writeJSON(path string, v any) error {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return writeAtomic(path, []byte(sb.String()))
}

func readJSON(path string, v any) error {
	b, err := readFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Create makes a new project folder. It refuses a folder that has content.
func Create(dir, name string) (*Project, error) {
	if es, err := os.ReadDir(dir); err == nil && len(es) > 0 {
		return nil, fmt.Errorf("folder %s is not empty", dir)
	}
	p := &Project{ID: NewID(), Name: name, Dir: dir, Properties: []KV{}, Environments: []Environment{}}
	return p, p.SaveMeta()
}

func (p *Project) SaveMeta() error { return writeJSON(filepath.Join(p.Dir, "project.json"), p) }

// Load reads the structure only; bodies stay on disk until opened.
func Load(dir string) (*Project, error) {
	p := &Project{Dir: dir}
	if err := readJSON(filepath.Join(dir, "project.json"), p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%s is not a MyToolKit project (no project.json)", dir)
		}
		return nil, err
	}
	ifs, _ := filepath.Glob(filepath.Join(escapeGlob(dir), "interfaces", "*", "interface.json"))
	for _, f := range ifs {
		i := &Interface{dir: filepath.Dir(f)}
		if err := readJSON(f, i); err != nil {
			return nil, err
		}
		rs, _ := filepath.Glob(filepath.Join(escapeGlob(i.dir), "requests", "*.req.json"))
		i.Requests = make([]*Request, len(rs))
		errs := make([]error, len(rs))
		var wg sync.WaitGroup
		for k, rf := range rs { // together, because each read can be slow
			wg.Add(1)
			go func() {
				defer wg.Done()
				i.Requests[k] = &Request{dir: filepath.Dir(rf)}
				errs[k] = readJSON(rf, i.Requests[k])
			}()
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return nil, err
		}
		p.Interfaces = append(p.Interfaces, i)
	}
	ms, _ := filepath.Glob(filepath.Join(escapeGlob(dir), "mocks", "*", "mock.json"))
	for _, f := range ms {
		m := &Mock{dir: filepath.Dir(f)}
		if err := readJSON(f, m); err != nil {
			return nil, err
		}
		p.Mocks = append(p.Mocks, m)
	}
	return p, nil
}

// escapeGlob protects [ in folder names. Windows has no glob escape character,
// so it is written as a one-character class.
func escapeGlob(s string) string { return strings.ReplaceAll(s, "[", "[[]") }

// inside joins a stored file name and refuses to leave the base folder, since
// project files can come from other people.
func inside(base, name string) (string, error) {
	if name == "" || !filepath.IsLocal(name) {
		return "", fmt.Errorf("invalid file name in project: %q", name)
	}
	return filepath.Join(base, name), nil
}

func readText(base, name string) (string, error) {
	f, err := inside(base, name)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(f)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if c, ok := texts.Load(f); ok {
		if c := c.(cached); c.mod.Equal(st.ModTime()) && c.size == st.Size() {
			return c.text, nil
		}
	}
	b, err := readFile(f)
	if err != nil {
		return "", err
	}
	if len(b) <= 1<<20 {
		texts.Store(f, cached{string(b), st.ModTime(), st.Size()})
	}
	return string(b), nil
}

// texts keeps opened bodies and scripts, because a virus scanner can make each
// read take many milliseconds. A changed file is read again.
var texts sync.Map

type cached struct {
	text string
	mod  time.Time
	size int64
}

func writeText(base, name, text string) error {
	f, err := inside(base, name)
	if err != nil {
		return err
	}
	texts.Delete(f)
	return writeAtomic(f, []byte(text))
}

func BodyExt(media, body string) string {
	t := strings.TrimSpace(body)
	switch {
	case strings.Contains(media, "json"), strings.HasPrefix(t, "{"), strings.HasPrefix(t, "["):
		return ".json"
	case strings.Contains(media, "xml"), strings.HasPrefix(t, "<"):
		return ".xml"
	}
	return ".txt"
}

// ---- interfaces and requests

func (p *Project) AddInterface(i *Interface) error {
	if i.ID == "" {
		i.ID = NewID()
	}
	base := filepath.Join(p.Dir, "interfaces")
	i.dir = filepath.Join(base, freeName(base, Slug(i.Name), ""))
	if i.Endpoints == nil {
		i.Endpoints = []string{}
	}
	if i.Operations == nil {
		i.Operations = []Operation{}
	}
	if err := p.SaveInterface(i); err != nil {
		return err
	}
	p.Interfaces = append(p.Interfaces, i)
	return nil
}

func (p *Project) SaveInterface(i *Interface) error {
	return writeJSON(filepath.Join(i.dir, "interface.json"), i)
}

func (i *Interface) WSDLDir() string { return filepath.Join(i.dir, "wsdl") }

func (i *Interface) WriteWSDL(name, text string) error { return writeText(i.WSDLDir(), name, text) }

func (p *Project) FindInterface(id string) *Interface {
	for _, i := range p.Interfaces {
		if i.ID == id {
			return i
		}
	}
	return nil
}

func (p *Project) FindRequest(id string) (*Interface, *Request) {
	for _, i := range p.Interfaces {
		for _, r := range i.Requests {
			if r.ID == id {
				return i, r
			}
		}
	}
	return nil, nil
}

func (p *Project) AddRequest(i *Interface, r *Request, body string) error {
	if r.ID == "" {
		r.ID = NewID()
	}
	r.InterfaceID = i.ID
	r.dir = filepath.Join(i.dir, "requests")
	ext := BodyExt(r.MediaType, body)
	base := strings.TrimSuffix(freeName(r.dir, Slug(r.Name), ".req.json", ".xml", ".json", ".txt"), ".req.json")
	r.BodyFile = base + ext
	if err := r.SaveBody(body); err != nil {
		return err
	}
	if err := p.SaveRequest(r); err != nil {
		return err
	}
	i.Requests = append(i.Requests, r)
	return nil
}

func (r *Request) metaFile() string {
	return filepath.Join(r.dir, strings.TrimSuffix(r.BodyFile, filepath.Ext(r.BodyFile))+".req.json")
}

func (p *Project) SaveRequest(r *Request) error {
	pw, err := secrets.Protect(r.Auth.Password)
	if err != nil {
		return err
	}
	r.Auth.Password = pw
	if r.CertPassword, err = secrets.Protect(r.CertPassword); err != nil {
		return err
	}
	if _, err := inside(r.dir, r.BodyFile); err != nil {
		return err
	}
	return writeJSON(r.metaFile(), r)
}

// Replace copies the editable fields of n into r and keeps its identity.
func (r *Request) Replace(n Request) {
	n.ID, n.InterfaceID, n.BodyFile, n.dir = r.ID, r.InterfaceID, r.BodyFile, r.dir
	*r = n
}

func (r *Request) Body() (string, error)   { return readText(r.dir, r.BodyFile) }
func (r *Request) SaveBody(s string) error { return writeText(r.dir, r.BodyFile, s) }

func (p *Project) DeleteRequest(id string) error {
	i, r := p.FindRequest(id)
	if r == nil {
		return fmt.Errorf("request not found")
	}
	if f, err := inside(r.dir, r.BodyFile); err == nil {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(r.metaFile()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for k, x := range i.Requests {
		if x == r {
			i.Requests = append(i.Requests[:k:k], i.Requests[k+1:]...)
			break
		}
	}
	return nil
}

// ---- mocks

func (p *Project) AddMock(m *Mock) error {
	if m.ID == "" {
		m.ID = NewID()
	}
	base := filepath.Join(p.Dir, "mocks")
	m.dir = filepath.Join(base, freeName(base, Slug(m.Name), ""))
	if m.Operations == nil {
		m.Operations = []*MockOperation{}
	}
	if err := p.SaveMock(m); err != nil {
		return err
	}
	p.Mocks = append(p.Mocks, m)
	return nil
}

func (p *Project) SaveMock(m *Mock) error { return writeJSON(filepath.Join(m.dir, "mock.json"), m) }

func (p *Project) FindMock(id string) *Mock {
	for _, m := range p.Mocks {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (m *Mock) FindOp(id string) *MockOperation {
	for _, o := range m.Operations {
		if o.ID == id {
			return o
		}
	}
	return nil
}

func (o *MockOperation) FindResponse(idOrName string) *MockResponse {
	for _, r := range o.Responses {
		if r.ID == idOrName {
			return r
		}
	}
	for _, r := range o.Responses {
		if r.Name == idOrName {
			return r
		}
	}
	return nil
}

func (m *Mock) opDir(o *MockOperation) string {
	if !filepath.IsLocal(o.Dir) {
		return filepath.Join(m.dir, "_invalid")
	}
	return filepath.Join(m.dir, o.Dir)
}

// AddOp adds the operation to the model; call SaveMock afterwards.
func (m *Mock) AddOp(o *MockOperation, script string) error {
	if o.ID == "" {
		o.ID = NewID()
	}
	if o.Dispatch == "" {
		o.Dispatch = "SEQUENCE"
	}
	if o.Responses == nil {
		o.Responses = []*MockResponse{}
	}
	o.Dir = freeName(m.dir, Slug(o.Name), "")
	o.ScriptFile = "dispatch.groovy"
	if err := os.MkdirAll(m.opDir(o), 0o755); err != nil {
		return err
	}
	if err := m.SaveScript(o, script); err != nil {
		return err
	}
	m.Operations = append(m.Operations, o)
	return nil
}

func (m *Mock) Script(o *MockOperation) (string, error) { return readText(m.opDir(o), o.ScriptFile) }
func (m *Mock) SaveScript(o *MockOperation, s string) error {
	return writeText(m.opDir(o), o.ScriptFile, s)
}

// AddResponse adds the response to the model; call SaveMock afterwards.
func (m *Mock) AddResponse(o *MockOperation, r *MockResponse, body string) error {
	if r.ID == "" {
		r.ID = NewID()
	}
	if r.Status == 0 {
		r.Status = 200
	}
	r.BodyFile = freeName(m.opDir(o), Slug(r.Name), BodyExt(r.MediaType, body))
	if err := m.SaveBody(o, r, body); err != nil {
		return err
	}
	o.Responses = append(o.Responses, r)
	return nil
}

func (m *Mock) Body(o *MockOperation, r *MockResponse) (string, error) {
	return readText(m.opDir(o), r.BodyFile)
}
func (m *Mock) SaveBody(o *MockOperation, r *MockResponse, s string) error {
	return writeText(m.opDir(o), r.BodyFile, s)
}

func (m *Mock) DeleteResponse(o *MockOperation, id string) error {
	for k, r := range o.Responses {
		if r.ID != id {
			continue
		}
		f, err := inside(m.opDir(o), r.BodyFile)
		if err != nil {
			return err
		}
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		o.Responses = append(o.Responses[:k:k], o.Responses[k+1:]...)
		return nil
	}
	return fmt.Errorf("response not found")
}

// Lookup resolves a ${name}: environment first, then project property. It also
// accepts SoapUI's ${#Project#name} and ${#Env#name}.
func (p *Project) Lookup(name string) (string, bool) {
	name = strings.TrimPrefix(strings.TrimPrefix(name, "#Project#"), "#Env#")
	for _, e := range p.Environments {
		if e.Name == p.ActiveEnv {
			for _, v := range e.Vars {
				if v.Name == name && !v.Disabled {
					return v.Value, true
				}
			}
		}
	}
	for _, v := range p.Properties {
		if v.Name == name && !v.Disabled {
			return v.Value, true
		}
	}
	return "", false
}

// DeleteMock removes the mock and its files from disk.
func (p *Project) DeleteMock(id string) error {
	for k, m := range p.Mocks {
		if m.ID != id {
			continue
		}
		if filepath.Dir(m.dir) != filepath.Join(p.Dir, "mocks") {
			return fmt.Errorf("unexpected mock folder %s", m.dir)
		}
		if err := os.RemoveAll(m.dir); err != nil {
			return err
		}
		p.Mocks = append(p.Mocks[:k:k], p.Mocks[k+1:]...)
		return nil
	}
	return fmt.Errorf("mock not found")
}
