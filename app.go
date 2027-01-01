package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mytoolkit/internal/groovy"
	"mytoolkit/internal/httpclient"
	"mytoolkit/internal/logs"
	"mytoolkit/internal/mock"
	"mytoolkit/internal/project"
	"mytoolkit/internal/soapui"
	"mytoolkit/internal/wsdl"
)

type config struct {
	Projects []string `json:"projects"`
}

// App is what the window can call.
type App struct {
	ctx     context.Context
	cfgFile string
	mocks   *mock.Manager
	db      *databases
	ai      *assistant
	logs    logsAt

	mu       sync.Mutex
	projects []*project.Project
	problems []string
	sending  map[string]context.CancelFunc
	history  []HistoryItem
	histSeq  int
	dirty    int
	// unopened keeps projects that could not be read, so they stay on the list.
	unopened []string
	// loaded is closed when the projects of the last session are read.
	loaded chan struct{}
	// onShown notes the time when the window shows its first picture.
	onShown func(page PageTimes)
}

// PageTimes says when the page reached each step, in milliseconds since 1970.
type PageTimes struct {
	Asked    float64 `json:"asked"`    // the browser asked for the page
	Answered float64 `json:"answered"` // the page arrived
	Files    float64 `json:"files"`    // its script and styles arrived
	Runs     float64 `json:"runs"`     // the program in the page began to show itself
}

// Shown is called by the window once it is drawn.
func (a *App) Shown(page PageTimes) {
	if a.onShown != nil {
		a.onShown(page)
	}
}

func NewApp() *App {
	base := os.Getenv("MYTOOLKIT_CONFIG") // used by the tests
	if base == "" {
		d, err := os.UserConfigDir()
		if err != nil {
			d = "."
		}
		base = filepath.Join(d, "MyToolKit")
	}
	db, err := openDatabases(base)
	a := &App{db: db, ai: newAssistant(base), cfgFile: filepath.Join(base, "config.json"), mocks: mock.NewManager(), sending: map[string]context.CancelFunc{}, loaded: make(chan struct{})}
	a.logs.history = logs.NewHistory(base)
	a.logs.alerts = logs.NewAlerts(base)
	if err != nil {
		a.problems = append(a.problems, err.Error())
	}
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.mocks.OnEntry = func(e mock.Entry) { runtime.EventsEmit(ctx, "traffic", e) }
	go a.loadProjects() // the window opens meanwhile
	go a.restoreLogs()
}

func (a *App) loadProjects() {
	defer close(a.loaded)
	var c config
	b, err := os.ReadFile(a.cfgFile)
	if err != nil {
		return
	}
	if err := json.Unmarshal(b, &c); err != nil {
		a.problems = append(a.problems, "The list of open projects could not be read: "+err.Error())
		return
	}
	ps, errs := make([]*project.Project, len(c.Projects)), make([]error, len(c.Projects))
	var wg sync.WaitGroup
	for i, d := range c.Projects {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ps[i], errs[i] = project.Load(d)
		}()
	}
	wg.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, d := range c.Projects {
		if errs[i] != nil {
			a.unopened = append(a.unopened, d)
			a.problems = append(a.problems, fmt.Sprintf("Project %s was not opened: %v", d, errs[i]))
			continue
		}
		a.projects = append(a.projects, ps[i])
	}
}

func (a *App) beforeClose(ctx context.Context) bool {
	a.mu.Lock()
	n := a.dirty
	a.mu.Unlock()
	if n == 0 {
		return false
	}
	r, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type: runtime.QuestionDialog, Title: "Unsaved changes",
		Message: fmt.Sprintf("%d tab(s) have unsaved or uncommitted changes. Close and lose them?", n), DefaultButton: "No",
	})
	return err == nil && r != "Yes"
}

func (a *App) shutdown(context.Context) {
	a.mocks.StopAll()
	a.ai.closeAll()
	a.db.closeAll() // rolls back what was not committed
}

// SetDirty tells the app how many tabs have unsaved changes.
func (a *App) SetDirty(n int) {
	a.mu.Lock()
	a.dirty = n
	a.mu.Unlock()
}

func (a *App) saveConfig() error {
	c := config{Projects: []string{}}
	for _, p := range a.projects {
		c.Projects = append(c.Projects, p.Dir)
	}
	for _, d := range a.unopened {
		if !slices.ContainsFunc(c.Projects, func(o string) bool { return strings.EqualFold(o, d) }) {
			c.Projects = append(c.Projects, d)
		}
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	if err := os.MkdirAll(filepath.Dir(a.cfgFile), 0o755); err != nil {
		return err
	}
	return os.WriteFile(a.cfgFile, b, 0o644)
}

func (a *App) find(id string) (*project.Project, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.projects {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, errors.New("this project is no longer open")
}

// ---- views

type RequestItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Method    string `json:"method"`
	Operation string `json:"operation"`
}
type InterfaceView struct {
	project.Interface
	Requests []RequestItem `json:"requests"`
}
type MockView struct {
	project.Mock
	Running bool `json:"running"`
}
type ProjectView struct {
	ID           string                `json:"id"`
	Name         string                `json:"name"`
	Dir          string                `json:"dir"`
	Properties   []project.KV          `json:"properties"`
	Environments []project.Environment `json:"environments"`
	ActiveEnv    string                `json:"activeEnv"`
	ImportNotes  []string              `json:"importNotes"`
	Interfaces   []InterfaceView       `json:"interfaces"`
	Mocks        []MockView            `json:"mocks"`
}

func (a *App) view(p *project.Project, run map[string]bool) ProjectView {
	v := ProjectView{ID: p.ID, Name: p.Name, Dir: p.Dir, Properties: p.Properties, Environments: p.Environments, ActiveEnv: p.ActiveEnv, ImportNotes: p.ImportNotes, Interfaces: []InterfaceView{}, Mocks: []MockView{}}
	for _, i := range p.Interfaces {
		iv := InterfaceView{Interface: *i, Requests: []RequestItem{}}
		iv.Interface.Requests = nil
		for _, r := range i.Requests {
			iv.Requests = append(iv.Requests, RequestItem{r.ID, r.Name, r.Method, r.Operation})
		}
		v.Interfaces = append(v.Interfaces, iv)
	}
	for _, m := range p.Mocks {
		v.Mocks = append(v.Mocks, MockView{*m, run[m.ID]})
	}
	return v
}

// State is returned as JSON so that it is a snapshot taken under the lock.
func (a *App) State() (json.RawMessage, error) {
	<-a.loaded
	run := map[string]bool{}
	for _, id := range a.mocks.Running() {
		run[id] = true
	}
	a.mu.Lock()
	ps := append([]*project.Project(nil), a.projects...)
	probs := append([]string{}, a.problems...)
	a.mu.Unlock()
	parts := []json.RawMessage{}
	for _, p := range ps {
		p.Mu.RLock()
		b, err := json.Marshal(a.view(p, run))
		p.Mu.RUnlock()
		if err != nil {
			return nil, err
		}
		parts = append(parts, b)
	}
	return json.Marshal(map[string]any{"projects": parts, "problems": probs})
}

// ---- projects

func (a *App) add(p *project.Project) (string, error) {
	<-a.loaded
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, o := range a.projects {
		if strings.EqualFold(o.Dir, p.Dir) {
			return o.ID, nil
		}
		if o.ID == p.ID {
			return "", fmt.Errorf("a copy of this project is already open from %s", o.Dir)
		}
	}
	a.projects = append(a.projects, p)
	return p.ID, a.saveConfig()
}

func defaultRoot() string {
	if d := os.Getenv("MYTOOLKIT_CONFIG"); d != "" {
		return filepath.Join(d, "projects")
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, "MyToolKit")
}

// freeDir gives a folder that does not exist yet.
func freeDir(root, name string) string {
	for i := 1; ; i++ {
		d := filepath.Join(root, project.Slug(name))
		if i > 1 {
			d = fmt.Sprintf("%s-%d", d, i)
		}
		if _, err := os.Lstat(d); errors.Is(err, os.ErrNotExist) {
			return d
		}
	}
}

func (a *App) NewProject(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("enter a project name")
	}
	p, err := project.Create(freeDir(defaultRoot(), name), name)
	if err != nil {
		return "", err
	}
	return a.add(p)
}

func (a *App) OpenProject() (string, error) {
	d, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Open a MyToolKit project folder", DefaultDirectory: existing(defaultRoot())})
	if err != nil || d == "" {
		return "", err
	}
	p, err := project.Load(d)
	if err != nil {
		return "", err
	}
	return a.add(p)
}

func existing(d string) string {
	if _, err := os.Stat(d); err != nil {
		return ""
	}
	return d
}

// CloseProject takes it off the list; its files stay on disk.
func (a *App) CloseProject(id string) error {
	p, err := a.find(id)
	if err != nil {
		return err
	}
	for _, m := range p.Mocks {
		a.mocks.Stop(m.ID)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, o := range a.projects {
		if o == p {
			a.projects = append(a.projects[:i:i], a.projects[i+1:]...)
			break
		}
	}
	return a.saveConfig()
}

func (a *App) ShowFolder(id string) error {
	p, err := a.find(id)
	if err != nil {
		return err
	}
	return openFolder(p.Dir)
}

type WorkspaceItem struct {
	File   string `json:"file"`
	Exists bool   `json:"exists"`
}

// SoapUIWorkspace lists the projects of the default SoapUI workspace.
func (a *App) SoapUIWorkspace() []WorkspaceItem {
	out := []WorkspaceItem{}
	h, err := os.UserHomeDir()
	if err != nil {
		return out
	}
	fs, err := soapui.Workspace(filepath.Join(h, "default-soapui-workspace.xml"))
	if err != nil {
		return out
	}
	for _, f := range fs {
		st, err := os.Stat(f)
		out = append(out, WorkspaceItem{f, err == nil && !st.IsDir()})
	}
	return out
}

func (a *App) ChooseSoapUI() ([]string, error) {
	return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose SoapUI projects", Filters: []runtime.FileFilter{{DisplayName: "SoapUI project (*.xml)", Pattern: "*.xml"}}})
}

func (a *App) ImportSoapUI(file string) (string, error) {
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	for _, s := range []string{"-soapui-project", "_soapui-project"} {
		base = strings.TrimSuffix(base, s)
	}
	if err := os.MkdirAll(defaultRoot(), 0o755); err != nil {
		return "", err
	}
	// Work in a new folder that is removed again if the import fails.
	dir := freeDir(defaultRoot(), base)
	p, err := soapui.Import(file, dir)
	if err != nil {
		if _, e := os.Stat(dir); e == nil {
			_ = os.RemoveAll(dir)
		}
		return "", err
	}
	return a.add(p)
}

type Meta struct {
	Name         string                `json:"name"`
	Properties   []project.KV          `json:"properties"`
	Environments []project.Environment `json:"environments"`
	ActiveEnv    string                `json:"activeEnv"`
}

func (a *App) SaveMeta(pid string, m Meta) error {
	p, err := a.find(pid)
	if err != nil {
		return err
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("enter a project name")
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	p.Name, p.Properties, p.Environments, p.ActiveEnv = m.Name, m.Properties, m.Environments, m.ActiveEnv
	return p.SaveMeta()
}

func (a *App) DismissNotes(pid string) error {
	p, err := a.find(pid)
	if err != nil {
		return err
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	p.ImportNotes = nil
	return p.SaveMeta()
}

// ---- interfaces and requests

func (a *App) ChooseFile(title, pattern string) (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: title, Filters: []runtime.FileFilter{{DisplayName: pattern, Pattern: pattern}, {DisplayName: "All files", Pattern: "*.*"}}})
}

// AddWSDL loads the WSDL and makes a sample request for every operation.
func (a *App) AddWSDL(pid, loc string, skipTLS bool) error {
	p, err := a.find(pid)
	if err != nil {
		return err
	}
	set, err := wsdl.Load(a.ctx, loc, skipTLS)
	if err != nil {
		return fmt.Errorf("the WSDL was not loaded: %w", err)
	}
	d, err := set.Parse()
	if err != nil {
		return err
	}
	if len(d.Bindings) == 0 {
		return errors.New("this WSDL has no SOAP operations")
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	for _, b := range d.Bindings {
		i := &project.Interface{Name: b.Name.Local, Kind: "soap", SoapVersion: b.SoapVersion, Definition: loc, RootWSDL: set.Root, Endpoints: d.Endpoints[b.Name.Local]}
		for _, o := range b.Operations {
			i.Operations = append(i.Operations, project.Operation{Name: o.Name, SoapAction: o.Action, Input: o.Input.String(), Output: o.Output.String()})
		}
		if err := p.AddInterface(i); err != nil {
			return err
		}
		for n, t := range set.Files {
			if err := i.WriteWSDL(n, t); err != nil {
				return err
			}
		}
		for _, o := range b.Operations {
			r := &project.Request{Name: o.Name, Operation: o.Name, Kind: "soap", Method: "POST", SoapVersion: b.SoapVersion, SoapAction: o.Action, MediaType: "text/xml"}
			if len(i.Endpoints) > 0 {
				r.URL = i.Endpoints[0]
			}
			if err := p.AddRequest(i, r, d.Sample(o, b.SoapVersion, false)); err != nil {
				return err
			}
		}
	}
	return nil
}

// sample builds the message of an operation from the saved WSDL.
func sample(i *project.Interface, op string, output bool) (string, error) {
	if i == nil || i.RootWSDL == "" {
		return "", errors.New("this service has no saved WSDL")
	}
	set, err := wsdl.ReadDir(i.WSDLDir(), i.RootWSDL)
	if err != nil {
		return "", err
	}
	d, err := set.Parse()
	if err != nil {
		return "", err
	}
	for _, b := range d.Bindings {
		if b.Name.Local != i.Name && len(d.Bindings) > 1 {
			continue
		}
		for _, o := range b.Operations {
			if o.Name == op {
				return d.Sample(o, b.SoapVersion, output), nil
			}
		}
	}
	return "", fmt.Errorf("operation %q is not in the WSDL", op)
}

// NewRequest adds a request. An empty interface id makes a "Requests" group.
func (a *App) NewRequest(pid, iid, op, name string) (string, error) {
	p, err := a.find(pid)
	if err != nil {
		return "", err
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	i := p.FindInterface(iid)
	if i == nil {
		for _, x := range p.Interfaces {
			if x.Kind == "rest" && x.Name == "Requests" {
				i = x
			}
		}
		if i == nil {
			i = &project.Interface{Name: "Requests", Kind: "rest"}
			if err := p.AddInterface(i); err != nil {
				return "", err
			}
		}
	}
	r := &project.Request{Name: name, Operation: op, Kind: i.Kind, Method: "GET", SoapVersion: i.SoapVersion}
	if len(i.Endpoints) > 0 {
		r.URL = i.Endpoints[0]
	}
	body := ""
	if i.Kind == "soap" {
		r.Method, r.MediaType = "POST", "text/xml"
		for _, o := range i.Operations {
			if o.Name == op {
				r.SoapAction = o.SoapAction
			}
		}
		if body, err = sample(i, op, false); err != nil {
			body = `<soapenv:Envelope xmlns:soapenv="` + wsdl.Env11 + `">` + "\n   <soapenv:Header/>\n   <soapenv:Body>\n   </soapenv:Body>\n</soapenv:Envelope>"
		}
	}
	if r.Name == "" {
		r.Name = "New request"
	}
	err = p.AddRequest(i, r, body)
	return r.ID, err
}

type RequestData struct {
	Request project.Request `json:"request"`
	Body    string          `json:"body"`
}

func (a *App) GetRequest(pid, id string) (*RequestData, error) {
	p, err := a.find(pid)
	if err != nil {
		return nil, err
	}
	p.Mu.RLock()
	defer p.Mu.RUnlock()
	_, r := p.FindRequest(id)
	if r == nil {
		return nil, errors.New("this request was deleted")
	}
	b, err := r.Body()
	return &RequestData{*r, b}, err
}

func (a *App) SaveRequest(pid string, d RequestData) (*RequestData, error) {
	p, err := a.find(pid)
	if err != nil {
		return nil, err
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	_, r := p.FindRequest(d.Request.ID)
	if r == nil {
		return nil, errors.New("this request was deleted")
	}
	r.Replace(d.Request)
	if err := p.SaveRequest(r); err != nil {
		return nil, err
	}
	return &RequestData{*r, d.Body}, r.SaveBody(d.Body)
}

func (a *App) DuplicateRequest(pid, id string) (string, error) {
	p, err := a.find(pid)
	if err != nil {
		return "", err
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	i, r := p.FindRequest(id)
	if r == nil {
		return "", errors.New("this request was deleted")
	}
	b, err := r.Body()
	if err != nil {
		return "", err
	}
	c := *r
	c.ID, c.Name = "", r.Name+" copy"
	err = p.AddRequest(i, &c, b)
	return c.ID, err
}

func (a *App) DeleteRequest(pid, id string) error {
	p, err := a.find(pid)
	if err != nil {
		return err
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	return p.DeleteRequest(id)
}

type HistoryItem struct {
	ID        int                `json:"id"`
	Time      time.Time          `json:"time"`
	RequestID string             `json:"requestId"`
	Name      string             `json:"name"`
	Result    *httpclient.Result `json:"result"`
}

func (a *App) prepare(pid string, d RequestData) (*httpclient.Prepared, error) {
	p, err := a.find(pid)
	if err != nil {
		return nil, err
	}
	var missing []string
	x := groovy.Expander{Ctx: a.ctx, Vars: map[string]any{}, Lookup: func(n string) (any, bool) {
		p.Mu.RLock()
		defer p.Mu.RUnlock()
		v, ok := p.Lookup(n)
		return v, ok
	}, Missing: func(n string) { missing = append(missing, n) }}
	r, err := httpclient.Prepare(d.Request, d.Body, x.Expand)
	if err == nil && len(missing) > 0 {
		err = fmt.Errorf("these variables have no value: %s", strings.Join(missing, ", "))
	}
	return r, err
}

// Send sends what is on the screen, saved or not.
func (a *App) Send(pid, token string, d RequestData) (*httpclient.Result, error) {
	p, err := a.prepare(pid, d)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.mu.Lock()
	a.sending[token] = cancel
	a.mu.Unlock()
	res := httpclient.Send(ctx, d.Request, p)
	a.mu.Lock()
	delete(a.sending, token)
	// Large answers are shown but not kept.
	if len(res.Body)+len(res.SentBody) < 2<<20 {
		a.histSeq++
		a.history = append([]HistoryItem{{a.histSeq, time.Now(), d.Request.ID, d.Request.Name, res}}, a.history...)
		if len(a.history) > 50 {
			a.history = a.history[:50]
		}
	}
	a.mu.Unlock()
	return res, nil
}

func (a *App) CancelSend(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.sending[token]; c != nil {
		c()
	}
}

func (a *App) History(requestID string) []HistoryItem {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []HistoryItem{}
	for _, h := range a.history {
		if h.RequestID == requestID {
			out = append(out, h)
		}
	}
	return out
}

func (a *App) Curl(pid string, d RequestData) (string, error) {
	p, err := a.prepare(pid, d)
	if err != nil {
		return "", err
	}
	return p.Curl(d.Request.SkipTLS), nil
}

// ---- mocks

func (a *App) mock(pid, mid string) (*project.Project, *project.Mock, error) {
	p, err := a.find(pid)
	if err != nil {
		return nil, nil, err
	}
	p.Mu.Lock()
	if m := p.FindMock(mid); m != nil {
		return p, m, nil // the caller unlocks
	}
	p.Mu.Unlock()
	return nil, nil, errors.New("this mock was deleted")
}

func (a *App) StartMock(pid, mid string) error {
	p, err := a.find(pid)
	if err != nil {
		return err
	}
	return a.mocks.Start(p, mid)
}

func (a *App) StopMock(mid string) { a.mocks.Stop(mid) }

// NewMock makes a REST mock, or a SOAP mock with one response per operation.
func (a *App) NewMock(pid, iid, name string, port int, path string) (string, error) {
	p, err := a.find(pid)
	if err != nil {
		return "", err
	}
	if port < 1 || port > 65535 {
		return "", errors.New("the port must be between 1 and 65535")
	}
	if strings.TrimSpace(name) == "" {
		return "", errors.New("enter a name for the mock")
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	m := &project.Mock{Name: name, Kind: "rest", Port: port, Path: "/" + strings.Trim(path, "/")}
	i := p.FindInterface(iid)
	if i != nil && i.Kind == "soap" {
		m.Kind, m.InterfaceID = "soap", i.ID
	}
	if err := p.AddMock(m); err != nil {
		return "", err
	}
	if m.Kind == "soap" {
		for _, o := range i.Operations {
			op := &project.MockOperation{Name: o.Name, InterfaceID: i.ID, SoapAction: o.SoapAction, Input: o.Input}
			if err := m.AddOp(op, ""); err != nil {
				return "", err
			}
			body, err := sample(i, o.Name, true)
			if err != nil {
				return "", err
			}
			if err := m.AddResponse(op, &project.MockResponse{Name: "Response 1", MediaType: "text/xml"}, body); err != nil {
				return "", err
			}
		}
	}
	return m.ID, p.SaveMock(m)
}

type MockSettings struct {
	Name      string `json:"name"`
	Port      int    `json:"port"`
	Path      string `json:"path"`
	LocalOnly bool   `json:"localOnly"`
	RequireSA bool   `json:"requireSoapAction"`
}

// SaveMock restarts a running mock when its port or address changed.
func (a *App) SaveMock(pid, mid string, s MockSettings) error {
	if s.Port < 1 || s.Port > 65535 {
		return errors.New("the port must be between 1 and 65535")
	}
	p, m, err := a.mock(pid, mid)
	if err != nil {
		return err
	}
	moved := m.Port != s.Port || m.LocalOnly != s.LocalOnly
	m.Name, m.Port, m.Path, m.LocalOnly, m.RequireSA = s.Name, s.Port, "/"+strings.Trim(s.Path, "/"), s.LocalOnly, s.RequireSA
	err = p.SaveMock(m)
	p.Mu.Unlock()
	if err != nil || !moved {
		return err
	}
	for _, id := range a.mocks.Running() {
		if id == mid {
			a.mocks.Stop(mid)
			return a.mocks.Start(p, mid)
		}
	}
	return nil
}

func (a *App) DeleteMock(pid, mid string) error {
	p, err := a.find(pid)
	if err != nil {
		return err
	}
	a.mocks.Stop(mid)
	p.Mu.Lock()
	defer p.Mu.Unlock()
	return p.DeleteMock(mid)
}

func (a *App) AddMockOperation(pid, mid, method, path string) (string, error) {
	p, m, err := a.mock(pid, mid)
	if err != nil {
		return "", err
	}
	defer p.Mu.Unlock()
	path = "/" + strings.TrimLeft(strings.TrimSpace(path), "/")
	o := &project.MockOperation{Name: path, Method: strings.ToUpper(method), Path: path}
	if err := m.AddOp(o, ""); err != nil {
		return "", err
	}
	if err := m.AddResponse(o, &project.MockResponse{Name: "Response 1", MediaType: "application/json"}, "{\n}"); err != nil {
		return "", err
	}
	return o.ID, p.SaveMock(m)
}

func (a *App) GetScript(pid, mid, oid string) (string, error) {
	p, m, err := a.mock(pid, mid)
	if err != nil {
		return "", err
	}
	defer p.Mu.Unlock()
	o := m.FindOp(oid)
	if o == nil {
		return "", errors.New("this operation was deleted")
	}
	return m.Script(o)
}

type OpSettings struct {
	Name            string         `json:"name"`
	Method          string         `json:"method"`
	Path            string         `json:"path"`
	Dispatch        string         `json:"dispatch"`
	XPath           string         `json:"xpath"`
	Rules           []project.Rule `json:"rules"`
	DefaultResponse string         `json:"defaultResponse"`
	Script          string         `json:"script"`
}

func (a *App) SaveOperation(pid, mid, oid string, s OpSettings) error {
	p, m, err := a.mock(pid, mid)
	if err != nil {
		return err
	}
	defer p.Mu.Unlock()
	o := m.FindOp(oid)
	if o == nil {
		return errors.New("this operation was deleted")
	}
	o.Name, o.Method, o.Path, o.Dispatch, o.XPath, o.Rules, o.DefaultResponse = s.Name, s.Method, s.Path, s.Dispatch, s.XPath, s.Rules, s.DefaultResponse
	if err := m.SaveScript(o, s.Script); err != nil {
		return err
	}
	return p.SaveMock(m)
}

type ScriptProblem struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func (a *App) CheckScript(src string) []ScriptProblem {
	out := []ScriptProblem{}
	for _, e := range groovy.Check(src) {
		out = append(out, ScriptProblem{e.Line, e.Msg})
	}
	return out
}

type ResponseData struct {
	Response project.MockResponse `json:"response"`
	Body     string               `json:"body"`
}

func (a *App) GetResponse(pid, mid, oid, rid string) (*ResponseData, error) {
	p, m, err := a.mock(pid, mid)
	if err != nil {
		return nil, err
	}
	defer p.Mu.Unlock()
	if o := m.FindOp(oid); o != nil {
		for _, r := range o.Responses {
			if r.ID == rid {
				b, err := m.Body(o, r)
				return &ResponseData{*r, b}, err
			}
		}
	}
	return nil, errors.New("this response was deleted")
}

// SaveResponse adds the response when it has no id.
func (a *App) SaveResponse(pid, mid, oid string, d ResponseData) (string, error) {
	p, m, err := a.mock(pid, mid)
	if err != nil {
		return "", err
	}
	defer p.Mu.Unlock()
	o := m.FindOp(oid)
	if o == nil {
		return "", errors.New("this operation was deleted")
	}
	if strings.TrimSpace(d.Response.Name) == "" {
		return "", errors.New("enter a name for the response")
	}
	for _, r := range o.Responses {
		if r.Name == d.Response.Name && r.ID != d.Response.ID {
			return "", fmt.Errorf("there is already a response named %q", r.Name)
		}
	}
	if d.Response.ID == "" {
		n := d.Response
		if err := m.AddResponse(o, &n, d.Body); err != nil {
			return "", err
		}
		return n.ID, p.SaveMock(m)
	}
	for _, r := range o.Responses {
		if r.ID != d.Response.ID {
			continue
		}
		old, file := r.Name, r.BodyFile
		*r = d.Response
		r.BodyFile = file
		if old != r.Name { // keep rules pointing at the renamed response
			if o.DefaultResponse == old {
				o.DefaultResponse = r.Name
			}
			for k := range o.Rules {
				if o.Rules[k].Response == old {
					o.Rules[k].Response = r.Name
				}
			}
		}
		if err := m.SaveBody(o, r, d.Body); err != nil {
			return "", err
		}
		return r.ID, p.SaveMock(m)
	}
	return "", errors.New("this response was deleted")
}

func (a *App) DeleteResponse(pid, mid, oid, rid string) error {
	p, m, err := a.mock(pid, mid)
	if err != nil {
		return err
	}
	defer p.Mu.Unlock()
	o := m.FindOp(oid)
	if o == nil {
		return errors.New("this operation was deleted")
	}
	if err := m.DeleteResponse(o, rid); err != nil {
		return err
	}
	return p.SaveMock(m)
}

func (a *App) Traffic() []mock.Entry             { return a.mocks.Log() }
func (a *App) TrafficEntry(id int64) *mock.Entry { return a.mocks.Entry(id) }
func (a *App) ClearTraffic()                     { a.mocks.ClearLog() }

// Confirm shows a native question.
func (a *App) Confirm(title, msg string) (bool, error) {
	r, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: title, Message: msg, DefaultButton: "No"})
	return r == "Yes", err
}

// SaveBytes asks for a file name and writes a decoded file. It gives an empty
// text when the user cancels.
func (a *App) SaveBytes(name, b64 string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", err
	}
	f, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Save file", DefaultFilename: name})
	if err != nil || f == "" {
		return "", err
	}
	return f, os.WriteFile(f, b, 0o644)
}
