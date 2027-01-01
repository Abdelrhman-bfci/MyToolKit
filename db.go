package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mytoolkit/internal/oracle"
)

// databases is the SQL part of the app. Each SQL sheet has its own session, so
// a commit in one sheet never commits the work of another.
type databases struct {
	dir     string
	conns   *oracle.Store
	history *oracle.History

	mu      sync.Mutex
	sheets  map[string]*oracle.Session // by tab key
	opening map[string]context.CancelFunc
	// refused remembers logins Oracle rejected. A wrong saved password is not
	// tried again by itself, because that can lock the account.
	refused map[string]string
	// typed keeps passwords the user did not want to save, in memory only, so
	// each new sheet does not ask again.
	typed map[string]string
}

func openDatabases(dir string) (*databases, error) {
	st, err := oracle.OpenStore(filepath.Join(dir, "connections.json"))
	return &databases{dir: dir, conns: st, history: oracle.OpenHistory(filepath.Join(dir, "sql-history.jsonl")), sheets: map[string]*oracle.Session{}, opening: map[string]context.CancelFunc{}, refused: map[string]string{}, typed: map[string]string{}}, err
}

func (d *databases) closeAll() {
	d.mu.Lock()
	var wg sync.WaitGroup
	for k, s := range d.sheets {
		delete(d.sheets, k)
		wg.Add(1)
		go func() { defer wg.Done(); s.Close() }()
	}
	d.mu.Unlock()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(4 * time.Second): // a dead network must not keep the app open; Oracle then rolls back itself
	}
}

func (d *databases) sheet(key string) (*oracle.Session, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s := d.sheets[key]; s != nil {
		return s, nil
	}
	return nil, errors.New("this sheet is not connected. Run again to connect")
}

func (a *App) Connections() []oracle.Conn { return a.db.conns.List() }

type FoundConns struct {
	File  string        `json:"file"`
	Conns []oracle.Conn `json:"conns"`
	Notes []string      `json:"notes"`
}

// SQLDeveloperConnections lists what can be imported. Nothing is written there.
func (a *App) SQLDeveloperConnections() (*FoundConns, error) {
	f := oracle.SQLDeveloperFile()
	out := &FoundConns{File: f, Conns: []oracle.Conn{}, Notes: []string{}}
	if f == "" {
		return out, nil
	}
	cs, notes, err := oracle.ReadSQLDeveloper(f)
	out.Conns, out.Notes = append(out.Conns, cs...), append(out.Notes, notes...)
	return out, err
}

// ImportConnections adds the chosen ones, by position in the list.
func (a *App) ImportConnections(chosen []int) (int, error) {
	f, err := a.SQLDeveloperConnections()
	if err != nil {
		return 0, err
	}
	var cs []oracle.Conn
	for _, i := range chosen {
		if i >= 0 && i < len(f.Conns) {
			cs = append(cs, f.Conns[i])
		}
	}
	return a.db.conns.Import(cs)
}

func (a *App) SaveConnection(c oracle.Conn) (string, error) {
	id, err := a.db.conns.Save(c)
	if err == nil {
		a.db.mu.Lock()
		delete(a.db.typed, id)
		if c.Password != "saved" {
			delete(a.db.refused, id)
		}
		a.db.mu.Unlock()
	}
	return id, err
}

func (a *App) DeleteConnection(id string) error { return a.db.conns.Delete(id) }

// TestConnection logs in once and out again.
func (a *App) TestConnection(c oracle.Conn) error {
	pw := c.Password
	if pw == "saved" {
		old, err := a.db.conns.Get(c.ID)
		if err != nil {
			return err
		}
		if pw, err = old.Reveal(); err != nil {
			return err
		}
	}
	if pw == "" {
		return errors.New("enter the password")
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	s, err := oracle.Connect(ctx, c, pw)
	if err != nil {
		return err
	}
	s.Close()
	return nil
}

type Opened struct {
	NeedPassword bool   `json:"needPassword"`
	Message      string `json:"message"`
	Schema       string `json:"schema"`
}

// OpenSheet logs in for one sheet. Without a password it uses the saved one.
func (a *App) OpenSheet(key, connID, password string, remember bool) (*Opened, error) {
	d := a.db
	if s, err := d.sheet(key); err == nil {
		return &Opened{Schema: s.Schema()}, nil
	}
	c, err := d.conns.Get(connID)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	msg, refused := d.refused[connID]
	typed := d.typed[connID]
	d.mu.Unlock()
	if password == "" {
		if refused {
			return &Opened{NeedPassword: true, Message: msg}, nil
		}
		if password, err = c.Reveal(); err != nil {
			return &Opened{NeedPassword: true, Message: err.Error()}, nil
		}
		if password == "" {
			password = typed
		}
		if password == "" {
			return &Opened{NeedPassword: true}, nil
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	d.mu.Lock()
	if d.opening[key] != nil {
		d.mu.Unlock()
		return nil, errors.New("this sheet is already connecting")
	}
	d.opening[key] = stop
	d.mu.Unlock()
	s, err := oracle.Connect(ctx, c, password)
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.opening, key)
	if err != nil {
		if m := err.Error(); strings.Contains(m, "ORA-01017") || strings.Contains(m, "ORA-28000") || strings.Contains(m, "ORA-28001") {
			d.refused[connID] = m
			delete(d.typed, connID)
			return &Opened{NeedPassword: true, Message: m}, nil
		}
		return nil, err
	}
	delete(d.refused, connID)
	d.typed[connID] = password
	d.sheets[key] = s
	if remember {
		if err := d.conns.SetPassword(connID, password); err != nil {
			return nil, fmt.Errorf("connected, but the password was not saved: %w", err)
		}
	}
	return &Opened{Schema: s.Schema()}, nil
}

// CloseSheet rolls back what was not committed and logs out.
func (a *App) CloseSheet(key string) {
	a.db.mu.Lock()
	s := a.db.sheets[key]
	delete(a.db.sheets, key)
	if stop := a.db.opening[key]; stop != nil {
		stop()
	}
	a.db.mu.Unlock()
	if s != nil {
		s.Close()
	}
}

type Prepared struct {
	oracle.Statement
	Letters string `json:"letters"` // letters this database would lose
}

// PrepareSQL splits the text and says what to ask before running it.
func (a *App) PrepareSQL(key, text string) ([]Prepared, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return nil, err
	}
	out := []Prepared{}
	for _, st := range oracle.Split(text) {
		p := Prepared{Statement: st}
		if st.Kind != "none" && st.Error == "" {
			p.Letters = s.Unstorable(st.Text)
		}
		out = append(out, p)
	}
	return out, nil
}

// StatementStarts tells where each statement of a sheet begins. It needs no connection.
func (a *App) StatementStarts(text string) []int {
	out := []int{}
	for _, st := range oracle.Split(text) {
		out = append(out, st.Start)
	}
	return out
}

func (a *App) RunSQL(key string, st oracle.Statement, binds []oracle.Bind) (*oracle.Result, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return nil, err
	}
	r := s.Run(st, binds)
	if r.Lost {
		a.db.mu.Lock()
		if a.db.sheets[key] == s {
			delete(a.db.sheets, key)
		}
		a.db.mu.Unlock()
	}
	if st.Kind != "none" {
		a.db.history.Add(oracle.Past{Time: time.Now(), Conn: s.Conn.Name, SQL: st.Text, Ms: r.Ms, Error: r.Error})
	}
	return r, nil
}

func (a *App) FetchRows(key string, cursor, n int) (*oracle.Page, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return nil, err
	}
	p := s.Fetch(cursor, n)
	return &p, nil
}

// ReadText gives a long text of the grid in full.
func (a *App) ReadText(key, owner, table, column, rowID string) (string, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return "", err
	}
	return s.ReadText(owner, table, column, rowID)
}

func (a *App) CloseResult(key string, cursor int) {
	if s, err := a.db.sheet(key); err == nil {
		s.CloseCursor(cursor)
	}
}

func (a *App) CancelSQL(key string) {
	a.db.mu.Lock()
	s, stop := a.db.sheets[key], a.db.opening[key]
	a.db.mu.Unlock()
	if stop != nil {
		stop()
	}
	if s != nil {
		s.Cancel()
	}
}

// EndTransaction commits or rolls back one sheet and tells whether changes are still open.
func (a *App) EndTransaction(key string, commit bool) (bool, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return false, err
	}
	err = s.End(commit)
	return s.Open(), err
}

func (a *App) ApplyEdits(key, owner, table string, changes []oracle.Change) (bool, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return false, err
	}
	err = s.Apply(owner, table, changes)
	return s.Open(), err
}

func (a *App) SQLNames(key string) (*oracle.Names, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return nil, err
	}
	return s.Names()
}

// ExportSQL asks for a file name and writes the whole result. It gives an
// empty text when the user cancels.
func (a *App) ExportSQL(key string, st oracle.Statement, binds []oracle.Bind, format, table string) (string, error) {
	s, err := a.db.sheet(key)
	if err != nil {
		return "", err
	}
	names := map[string]string{"csv": "CSV file", "xlsx": "Excel workbook", "sql": "INSERT statements"}
	if names[format] == "" {
		return "", errors.New("unknown format")
	}
	name := regexp.MustCompile(`[^\w.-]+`).ReplaceAllString(table, "_")
	if name == "" {
		name = "result"
	}
	f := os.Getenv("MYTOOLKIT_EXPORT") // used by the tests in place of the file dialog
	if f != "" {
		f += "." + format
	} else {
		f, err = runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Export result", DefaultFilename: strings.ToLower(name) + "." + format, Filters: []runtime.FileFilter{{DisplayName: names[format], Pattern: "*." + format}}})
	}
	if err != nil || f == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(f), "."+format) {
		f += "." + format
	}
	n, err := s.Export(st, binds, format, table, f)
	if err != nil {
		return "", fmt.Errorf("the export was not finished: %w", err)
	}
	return fmt.Sprintf("%d rows written to %s", n, f), nil
}

func (a *App) SQLHistory(text string) []oracle.Past { return a.db.history.Find(text) }

var sheetID = regexp.MustCompile(`^[0-9a-f]{12}$`)

func (d *databases) sheetFile(connID string, n int) (string, error) {
	if !sheetID.MatchString(connID) || n < 1 || n > 99 {
		return "", errors.New("unknown sheet")
	}
	return filepath.Join(d.dir, "sheets", fmt.Sprintf("%s-%d.sql", connID, n)), nil
}

// GetSheet gives the text that was in this sheet last time.
func (a *App) GetSheet(connID string, n int) (string, error) {
	f, err := a.db.sheetFile(connID, n)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(f)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

func (a *App) SaveSheet(connID string, n int, text string) error {
	f, err := a.db.sheetFile(connID, n)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(f+".tmp", []byte(text), 0o600); err != nil {
		return err
	}
	return os.Rename(f+".tmp", f)
}

// ---- object browser. It has a session of its own for each connection, named
// browse:<id>, so looking around never waits for a running query.

func (a *App) browse(key string, f func(s *oracle.Session) error) error {
	s, err := a.db.sheet(key)
	if err != nil {
		return err
	}
	err = f(s)
	if err != nil && s.Closed() {
		a.db.mu.Lock()
		if a.db.sheets[key] == s {
			delete(a.db.sheets, key)
		}
		a.db.mu.Unlock()
	}
	return err
}

func (a *App) DBSchemas(key string) (out []string, err error) {
	err = a.browse(key, func(s *oracle.Session) error { out, err = s.Schemas(); return err })
	return out, err
}

func (a *App) DBObjects(key, owner, text string) (out *oracle.Objects, err error) {
	err = a.browse(key, func(s *oracle.Session) error { out, err = s.Objects(owner, text); return err })
	return out, err
}

func (a *App) DBFindColumns(key, owner, text string) (out []oracle.FoundColumn, err error) {
	err = a.browse(key, func(s *oracle.Session) error { out, err = s.FindColumns(owner, text); return err })
	return out, err
}

func (a *App) DBDetail(key, owner, kind, name, section string) (out *oracle.Section, err error) {
	err = a.browse(key, func(s *oracle.Session) error { out, err = s.Detail(owner, kind, name, section); return err })
	return out, err
}

func (a *App) DBResolve(key, name string) (out *oracle.Object, err error) {
	err = a.browse(key, func(s *oracle.Session) error { out, err = s.Resolve(name); return err })
	return out, err
}
