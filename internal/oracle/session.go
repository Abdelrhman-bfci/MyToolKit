package oracle

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	ora "github.com/sijms/go-ora/v2"
	"github.com/sijms/go-ora/v2/network"

	"mytoolkit/internal/secrets"
)

const (
	pageSize  = 200
	maxCell   = 100_000 // characters of one value shown in the grid
	maxOutput = 10_000  // lines of DBMS_OUTPUT
)

// Session is one login. All its work runs in one driver transaction that lives
// as long as the session, so nothing is committed by itself; COMMIT and
// ROLLBACK are sent as statements.
type Session struct {
	Conn Conn

	mu      sync.Mutex // one call at a time
	db      *sql.DB
	tx      *sql.Tx
	charset string
	schema  string
	cursors map[int]*cursor
	seq     int
	bad     map[rune]bool // letters the database cannot store in VARCHAR2
	good    map[rune]bool

	stopMu sync.Mutex
	stop   context.CancelFunc

	stateMu sync.Mutex
	open    bool // uncommitted changes
}

type cursor struct {
	rows  *sql.Rows
	stop  context.CancelFunc
	cols  []Column
	rowid bool
	size  map[int]int // see light
	extra int
}

type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Right    bool   `json:"right,omitempty"` // numbers
	Fixed    bool   `json:"fixed,omitempty"` // cannot be edited here
	NotNull  bool   `json:"notNull,omitempty"`
	dataType string
	driver   string
}

// Page is a part of a result.
type Page struct {
	Rows   [][]*string `json:"rows"`
	RowIDs []string    `json:"rowIds,omitempty"`
	Cut    [][2]int    `json:"cut,omitempty"` // row and column of values that were shortened
	More   bool        `json:"more"`
	Open   bool        `json:"open"`
	Error  string      `json:"error,omitempty"`
}

type Result struct {
	Page
	Kind      string   `json:"kind"`
	Verb      string   `json:"verb"`
	Columns   []Column `json:"columns"`
	Cursor    int      `json:"cursor"`
	Affected  int64    `json:"affected"`
	Ms        int64    `json:"ms"`
	Output    []string `json:"output"`
	Notes     []string `json:"notes"`
	Owner     string   `json:"owner,omitempty"`
	Table     string   `json:"table,omitempty"`
	Source    []string `json:"source,omitempty"` // owner and table when a row can be read again, also on a read-only connection
	ErrorAt   int      `json:"errorAt"`          // position in the statement, -1 when unknown
	ErrorLine int      `json:"errorLine,omitempty"`
	Cancelled bool     `json:"cancelled,omitempty"`
	Lost      bool     `json:"lost,omitempty"`
}

type Bind struct {
	Name  string `json:"name"`
	Type  string `json:"type"` // text, date or null
	Value string `json:"value"`
}

func Connect(ctx context.Context, c Conn, password string) (*Session, error) {
	opts := map[string]string{"CONNECT TIMEOUT": "15", "PROGRAM": "MyToolKit"}
	if c.SID != "" {
		opts["SID"] = c.SID
	}
	if c.Role != "" {
		opts["DBA PRIVILEGE"] = c.Role
	}
	db, err := sql.Open("oracle", ora.BuildUrl(c.Host, c.Port, c.Service, c.User, password, opts))
	if err != nil {
		return nil, errors.New("this connection's address is not valid")
	}
	db.SetMaxOpenConns(1)
	// The transaction must outlive ctx, so only the login itself is limited by it.
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, clean(err)
	}
	tx, err := db.Begin()
	if err != nil {
		db.Close()
		return nil, clean(err)
	}
	s := &Session{Conn: c, db: db, tx: tx, cursors: map[int]*cursor{}, bad: map[rune]bool{}, good: map[rune]bool{}}
	err = tx.QueryRowContext(ctx, `select (select value from nls_database_parameters where parameter = 'NLS_CHARACTERSET'), sys_context('userenv', 'current_schema') from dual`).Scan(&s.charset, &s.schema)
	if err != nil {
		s.Close()
		return nil, clean(err)
	}
	_, _ = tx.ExecContext(ctx, `begin dbms_output.enable(null); end;`) // a user without DBMS_OUTPUT can still work
	return s, nil
}

// Password gives the stored password of a connection.
func (c Conn) Reveal() (string, error) { return secrets.Reveal(c.Password) }

// Close rolls back first: Oracle commits open changes on a normal logoff.
func (s *Session) Close() {
	s.Cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.end()
}

func (s *Session) end() {
	for id := range s.cursors {
		s.closeCursor(id)
	}
	if s.tx != nil {
		_, _ = s.tx.Exec("ROLLBACK")
		_ = s.tx.Rollback()
		s.tx = nil
	}
	_ = s.db.Close()
	s.setOpen(false)
}

func (s *Session) setOpen(v bool) { s.stateMu.Lock(); s.open = v; s.stateMu.Unlock() }

// Open tells whether there are uncommitted changes.
func (s *Session) Open() bool { s.stateMu.Lock(); defer s.stateMu.Unlock(); return s.open }

// Schema is the schema names are looked up in.
func (s *Session) Schema() string { return s.schema }

// Cancel stops the statement that is running now.
func (s *Session) Cancel() {
	s.stopMu.Lock()
	if s.stop != nil {
		s.stop()
	}
	s.stopMu.Unlock()
}

func (s *Session) begin() (context.Context, context.CancelFunc) {
	ctx, stop := context.WithCancel(context.Background())
	s.stopMu.Lock()
	s.stop = stop
	s.stopMu.Unlock()
	return ctx, stop
}

func (s *Session) finish() {
	s.stopMu.Lock()
	s.stop = nil
	s.stopMu.Unlock()
}

var errClosed = errors.New("the connection is closed; run again to connect")
var posNote = regexp.MustCompile(`\s*error occur at position: -?\d+\s*$`)
var atLine = regexp.MustCompile(`(?i)\bline (\d+)`)

func clean(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(strings.TrimSpace(posNote.ReplaceAllString(err.Error(), "")))
}

func lost(err error) bool {
	if err == nil {
		return false
	}
	var ne net.Error
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) || errors.As(err, &ne) || errors.Is(err, sql.ErrTxDone) || errors.Is(err, sql.ErrConnDone) {
		return true
	}
	var oe *network.OracleError
	if errors.As(err, &oe) {
		switch oe.ErrCode {
		case 28, 1012, 1033, 1034, 1089, 1092, 2396, 3113, 3114, 3135, 12537, 12547, 12570, 12571:
			return true
		}
	}
	return false
}

func (s *Session) fail(r *Result, text string, err error) {
	r.ErrorAt = -1
	r.Error = clean(err).Error()
	if lost(err) {
		r.Lost = true
		r.Error = "The connection was lost: " + r.Error
		if s.Open() {
			r.Error += "\nOracle rolls back the changes that were not committed."
		}
		s.end()
		return
	}
	var oe *network.OracleError
	if errors.As(err, &oe) {
		r.Cancelled = oe.ErrCode == 1013
		if r.Kind == "block" {
			if m := atLine.FindStringSubmatch(r.Error); m != nil {
				r.ErrorLine, _ = strconv.Atoi(m[1])
			}
		} else if p := oe.ErrPos(); p > 0 && !r.Cancelled {
			r.ErrorAt = s.position(text, p)
		}
	}
	if errors.Is(err, context.Canceled) {
		r.Cancelled = true
	}
	if r.Cancelled {
		r.Error = "Stopped"
	}
}

// position turns Oracle's position, counted in database bytes, into an editor position.
func (s *Session) position(text string, p int) int {
	n := 0
	single := !strings.Contains(s.charset, "UTF")
	for i, r := range text {
		if n >= p {
			return newPositions(text).utf16(i)
		}
		if single {
			n++
		} else {
			n += len(string(r))
		}
	}
	return newPositions(text).utf16(len(text))
}

// Run executes one statement.
func (s *Session) Run(st Statement, binds []Bind) *Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := &Result{Kind: st.Kind, Verb: st.Verb, Columns: []Column{}, Output: []string{}, Notes: []string{}, ErrorAt: -1, Page: Page{Rows: [][]*string{}}}
	if s.tx == nil {
		r.Error, r.Lost = errClosed.Error(), true
		return r
	}
	if st.Error != "" {
		r.Error = st.Error
		return r
	}
	if st.Kind == "none" {
		return r
	}
	t := time.Now()
	defer func() { r.Ms = time.Since(t).Milliseconds(); r.Page.Open = s.Open() }()
	if s.Conn.ReadOnly {
		if st.Kind != "query" && st.Kind != "describe" {
			r.Error = "This connection is read only, so only queries can run"
			return r
		}
		// Fresh data for every query, and Oracle itself refuses changes.
		_, err := s.tx.Exec("ROLLBACK")
		if err == nil {
			_, err = s.tx.Exec("SET TRANSACTION READ ONLY")
		}
		if err != nil {
			s.fail(r, st.Text, err)
			return r
		}
	}
	text, args, notes, err := s.args(st, binds)
	r.Notes = append(r.Notes, notes...)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	changed := text != st.Text
	st.Text = text
	switch st.Kind {
	case "describe":
		s.describe(r, st.Text)
	case "query":
		s.query(r, st.Text, args)
	default:
		s.exec(r, st, args)
	}
	if changed {
		r.ErrorAt = -1 // counted in the text with to_date
	}
	if !r.Lost {
		s.after(r)
	}
	return r
}

// args gives the values for the variables, and the text to run. Dates are sent
// as text inside to_date: the driver would send them with a time zone, which
// shifts comparisons by some hours and keeps Oracle from using a date index.
func (s *Session) args(st Statement, binds []Bind) (string, []any, []string, error) {
	var args []any
	var notes []string
	if st.Kind == "ddl" {
		return st.Text, nil, nil, nil
	}
	wrap := map[string]string{}
	for _, n := range bindUses(st.Text, st.Kind == "block") {
		var b *Bind
		for i := range binds {
			if strings.EqualFold(binds[i].Name, n) {
				b = &binds[i]
			}
		}
		if b == nil {
			return "", nil, nil, fmt.Errorf("the variable :%s has no value", n)
		}
		switch b.Type {
		case "null":
			args = append(args, "")
		case "date":
			d, err := parseTime(b.Value)
			if err != nil {
				return "", nil, nil, fmt.Errorf(":%s: %w", n, err)
			}
			if d.Nanosecond() != 0 {
				wrap[n] = "to_timestamp(%s, 'YYYY-MM-DD HH24:MI:SS.FF9')"
				args = append(args, d.Format("2006-01-02 15:04:05.000000000"))
			} else {
				wrap[n] = "to_date(%s, 'YYYY-MM-DD HH24:MI:SS')"
				args = append(args, d.Format("2006-01-02 15:04:05"))
			}
		default:
			if s.unstorable(b.Value) != "" {
				args = append(args, ora.NVarChar(b.Value))
				if st.Kind != "query" {
					notes = append(notes, fmt.Sprintf(":%s has letters that this database (%s) keeps only in NVARCHAR2 and NCLOB columns", n, s.charset))
				}
			} else {
				args = append(args, b.Value)
			}
		}
	}
	text := st.Text
	if len(wrap) > 0 {
		var sb strings.Builder
		at := 0
		for _, t := range scan(st.Text) {
			if t.kind != tBind {
				continue
			}
			if w := wrap[strings.ToUpper(st.Text[t.start+1:t.end])]; w != "" {
				sb.WriteString(st.Text[at:t.start])
				fmt.Fprintf(&sb, w, st.Text[t.start:t.end])
				at = t.end
			}
		}
		text = sb.String() + st.Text[at:]
	}
	return text, args, notes, nil
}

func (s *Session) query(r *Result, text string, args []any) {
	run, isEdit := text, false
	var owner, table string
	var types map[string]Column
	if o, t, q, ok := editable(text); ok {
		var err error
		if owner, table, types, err = s.tableColumns(o, t); err == nil && table != "" {
			run, isEdit = q, true
		} else if lost(err) {
			s.fail(r, text, err)
			return
		}
	}
	ctx, stop := s.begin()
	defer s.finish()
	rows, l, err := s.openRows(ctx, run, args, isEdit)
	if err != nil && isEdit && !lost(err) && ctx.Err() == nil { // no row address: show it without editing
		isEdit = false
		rows, l, err = s.openRows(ctx, text, args, false)
	}
	if err != nil {
		stop()
		s.fail(r, text, err)
		return
	}
	c := &cursor{rows: rows, stop: stop, rowid: isEdit}
	cts, err := rows.ColumnTypes()
	if err != nil {
		rows.Close()
		stop()
		s.fail(r, text, err)
		return
	}
	for _, ct := range cts {
		c.cols = append(c.cols, column(ct))
	}
	n := len(c.cols)
	if isEdit {
		n--
	}
	if l != nil {
		c.size, c.extra = l.size, l.extra
		n -= l.extra
		for i := range l.size {
			c.cols[i].Type, c.cols[i].Right = map[int]string{typeClob: "CLOB", typeBlob: "BLOB"}[l.cols[i].kind], false
		}
	}
	shown := c.cols[:n]
	if isEdit {
		for i := range shown {
			d, ok := types[shown[i].Name]
			shown[i].dataType, shown[i].Type, shown[i].NotNull = d.dataType, d.Type, d.NotNull
			shown[i].Fixed = !ok || d.Fixed || s.Conn.ReadOnly
		}
		r.Source = []string{owner, table}
		if !s.Conn.ReadOnly {
			r.Owner, r.Table = owner, table
		}
	}
	r.Columns = shown
	s.seq++
	s.cursors[s.seq] = c
	r.Cursor = s.seq
	r.Page = s.page(s.seq, pageSize)
	if r.Page.Error != "" {
		r.Lost = s.tx == nil
	}
}

var typeNames = map[string]string{"NCHAR": "VARCHAR2", "IBDouble": "BINARY_DOUBLE", "IBFloat": "BINARY_FLOAT", "TimeStampDTY": "TIMESTAMP", "TimeStampTZ_DTY": "TIMESTAMP WITH TIME ZONE", "TimeStampLTZ_DTY": "TIMESTAMP WITH LOCAL TIME ZONE",
	"IntervalDS_DTY": "INTERVAL DAY TO SECOND", "IntervalYM_DTY": "INTERVAL YEAR TO MONTH", "LongVarChar": "CLOB", "LongRaw": "BLOB", "OCIClobLocator": "CLOB", "OCIBlobLocator": "BLOB", "XMLType": "XMLTYPE"}

func column(ct *sql.ColumnType) Column {
	c := Column{Name: ct.Name(), driver: ct.DatabaseTypeName(), Type: ct.DatabaseTypeName(), Fixed: true}
	if n := typeNames[c.Type]; n != "" {
		c.Type = n
	}
	c.Right = c.Type == "NUMBER" || strings.HasPrefix(c.Type, "BINARY_")
	return c
}

func (s *Session) closeCursor(id int) {
	if c := s.cursors[id]; c != nil {
		_ = c.rows.Close()
		c.stop()
		delete(s.cursors, id)
	}
}

// CloseCursor frees a result that is no longer shown.
func (s *Session) CloseCursor(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeCursor(id)
}

// Fetch gives the next rows of a result.
func (s *Session) Fetch(id, n int) Page {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n < 1 || n > 5000 {
		n = pageSize
	}
	return s.page(id, n)
}

func (s *Session) page(id, n int) Page {
	p := Page{Rows: [][]*string{}, Open: s.Open()}
	c := s.cursors[id]
	if c == nil {
		p.Error = "This result was closed. Run the query again to see more rows."
		return p
	}
	vals, ptrs := scanners(len(c.cols))
	for len(p.Rows) < n {
		if !c.rows.Next() {
			err := c.rows.Err()
			s.closeCursor(id)
			if err != nil {
				r := Result{}
				s.fail(&r, "", err)
				p.Error = r.Error
			}
			return p
		}
		if err := c.rows.Scan(ptrs...); err != nil {
			s.closeCursor(id)
			p.Error = "A value could not be read: " + clean(err).Error()
			return p
		}
		k := len(c.cols)
		if c.rowid {
			k--
			p.RowIDs = append(p.RowIDs, fmt.Sprint(vals[k]))
		}
		k -= c.extra
		row := make([]*string, k)
		for i := range k {
			t, null := show(vals[i], c.cols[i])
			if at, ok := c.size[i]; ok {
				size, none := show(vals[at], c.cols[at])
				if none {
					continue
				}
				if at == i {
					t = "(binary, " + size + " bytes)"
				} else if n, _ := strconv.Atoi(size); n > firstChars && len(utf16.Encode([]rune(t))) < n {
					p.Cut = append(p.Cut, [2]int{len(p.Rows), i})
				}
			} else if null {
				continue
			}
			if len(t) > maxCell {
				if u := []rune(t); len(u) > maxCell {
					t = string(u[:maxCell])
					p.Cut = append(p.Cut, [2]int{len(p.Rows), i})
				}
			}
			row[i] = &t
		}
		p.Rows = append(p.Rows, row)
	}
	p.More = true
	return p
}

func scanners(n int) ([]any, []any) {
	vals, ptrs := make([]any, n), make([]any, n)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	return vals, ptrs
}

func show(v any, c Column) (text string, null bool) {
	switch v := v.(type) {
	case nil:
		return "", true
	case string:
		return v, false
	case time.Time:
		switch c.driver {
		case "DATE":
			return v.Format("2006-01-02 15:04:05"), false
		case "TimeStampTZ_DTY":
			return v.Format("2006-01-02 15:04:05.999999999 -07:00"), false
		case "TimeStampLTZ_DTY":
			return v.Local().Format("2006-01-02 15:04:05.999999999 -07:00"), false
		}
		return v.Format("2006-01-02 15:04:05.999999999"), false
	case []byte:
		if c.driver == "RAW" {
			return strings.ToUpper(hex.EncodeToString(v)), false
		}
		return fmt.Sprintf("(binary, %d bytes)", len(v)), false
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64), false
	case float32:
		return strconv.FormatFloat(float64(v), 'g', -1, 32), false
	case int64:
		return strconv.FormatInt(v, 10), false
	case bool:
		return strconv.FormatBool(v), false
	}
	return "(" + strings.ToLower(c.Type) + ")", false
}

func (s *Session) exec(r *Result, st Statement, args []any) {
	ctx, stop := s.begin()
	defer stop()
	defer s.finish()
	res, err := s.tx.ExecContext(ctx, st.Text, args...)
	if err != nil {
		s.fail(r, st.Text, err)
		return
	}
	if st.Kind == "change" {
		r.Affected, _ = res.RowsAffected()
	}
	if st.Kind == "ddl" {
		s.compileErrors(r, st.Text)
	}
	if st.Verb == "ALTER" {
		_ = s.tx.QueryRow(`select sys_context('userenv', 'current_schema') from dual`).Scan(&s.schema)
	}
}

// compileErrors shows why a procedure, trigger or similar did not compile.
func (s *Session) compileErrors(r *Result, text string) {
	ts := code(scan(text))
	if !isBlock(ts) {
		return
	}
	for i := 1; i+1 < len(ts); i++ {
		kind := word(ts, i)
		switch kind {
		case "FUNCTION", "PROCEDURE", "PACKAGE", "TRIGGER", "TYPE":
			i++
			if word(ts, i) == "BODY" {
				kind += " BODY"
				i++
			}
			owner, name := s.schema, strings.Trim(word(ts, i), `"`)
			if i+2 < len(ts) && ts[i+1].up == "." {
				owner, name = name, strings.Trim(word(ts, i+2), `"`)
			}
			rows, err := s.tx.Query(`select line, position, text from all_errors where owner = :1 and name = :2 and type = :3 and attribute = 'ERROR' order by sequence`, owner, name, kind)
			if err != nil {
				return
			}
			defer rows.Close()
			var out []string
			for rows.Next() {
				var line, pos int
				var msg string
				if rows.Scan(&line, &pos, &msg) == nil {
					if r.ErrorLine == 0 {
						r.ErrorLine = line
					}
					out = append(out, fmt.Sprintf("Line %d, column %d: %s", line, pos, strings.TrimSpace(msg)))
				}
			}
			if len(out) > 0 {
				r.Error = name + " was saved but has errors\n" + strings.Join(out, "\n")
			}
			return
		}
	}
}

// after reads DBMS_OUTPUT and finds out whether changes are waiting.
func (s *Session) after(r *Result) {
	for len(r.Output) < maxOutput {
		var line sql.NullString
		var status int
		if _, err := s.tx.Exec(`begin dbms_output.get_line(:1, :2); end;`, ora.Out{Dest: &line, Size: 32767}, sql.Out{Dest: &status}); err != nil {
			if lost(err) {
				s.fail(r, "", err)
				return
			}
			break
		}
		if status != 0 {
			break
		}
		r.Output = append(r.Output, line.String)
	}
	if len(r.Output) == maxOutput {
		r.Notes = append(r.Notes, fmt.Sprintf("Only the first %d lines of DBMS_OUTPUT are shown", maxOutput))
	}
	if s.Conn.ReadOnly { // asking for the id would itself open a transaction here
		return
	}
	s.refreshOpen()
}

func (s *Session) refreshOpen() {
	var id sql.NullString
	if err := s.tx.QueryRow(`select dbms_transaction.local_transaction_id from dual`).Scan(&id); err == nil {
		s.setOpen(id.Valid && id.String != "")
	} else {
		s.setOpen(true) // unknown, so be careful
	}
}

// End commits or rolls back.
func (s *Session) End(commit bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return errClosed
	}
	q := "ROLLBACK"
	if commit {
		q = "COMMIT"
	}
	if _, err := s.tx.Exec(q); err != nil {
		r := Result{}
		s.fail(&r, q, err)
		return errors.New(r.Error)
	}
	s.refreshOpen()
	return nil
}

// Unstorable gives the letters of a statement that this database would turn
// into ? or ¿, because its character set does not have them.
func (s *Session) Unstorable(text string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return ""
	}
	var sb strings.Builder
	for _, t := range code(scan(text)) {
		sb.WriteString(text[t.start:t.end])
	}
	return s.unstorable(sb.String())
}

func (s *Session) unstorable(text string) string {
	if strings.Contains(s.charset, "UTF") {
		return ""
	}
	var ask []rune
	seen := map[rune]bool{}
	for _, r := range text {
		if r > 0x7e && !seen[r] {
			seen[r] = true
			if !s.bad[r] && !s.good[r] {
				ask = append(ask, r)
			}
		}
	}
	for len(ask) > 0 {
		n := min(len(ask), 300)
		parts := make([]string, n)
		for i, r := range ask[:n] {
			parts[i] = string(r)
		}
		var back string
		in := strings.Join(parts, "|")
		if err := s.tx.QueryRow(`select to_nchar(to_char(:1)) from dual`, ora.NVarChar(in)).Scan(&back); err != nil {
			return ""
		}
		got := strings.Split(back, "|")
		for i, r := range ask[:n] {
			if len(got) == n && got[i] == parts[i] {
				s.good[r] = true
			} else {
				s.bad[r] = true
			}
		}
		ask = ask[n:]
	}
	var out strings.Builder
	for _, r := range text {
		if seen[r] && s.bad[r] {
			seen[r] = false
			out.WriteRune(r)
		}
	}
	return out.String()
}

func parseTime(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	for _, f := range []string{"2006-01-02 15:04:05.999999999 -07:00", "2006-01-02 15:04:05.999999999", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(f, v); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a date like 2026-12-31 or 2026-12-31 23:59:00", v)
}
