// Package oracle keeps the database connections and runs SQL on them.
package oracle

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type tokKind int

const (
	tWord   tokKind = iota // names and keywords, also "quoted names"
	tText                  // string literals
	tNumber                // numbers
	tBind                  // :name
	tPunct                 // one character, or :=
	tNote                  // comments
	tSlash                 // a line that holds only /
)

type token struct {
	kind       tokKind
	start, end int
	up         string // upper case text of words and punctuation
}

func isName(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$' || r == '#'
}

// scan reads the text into tokens. An unclosed string or comment reaches to the end.
func scan(s string) []token {
	var out []token
	add := func(k tokKind, a, b int) {
		t := token{kind: k, start: a, end: b}
		if k == tWord || k == tPunct {
			t.up = s[a:b]
			if s[a] != '"' {
				t.up = strings.ToUpper(t.up)
			}
		}
		out = append(out, t)
	}
	until := func(from int, mark string) int {
		if k := strings.Index(s[from:], mark); k >= 0 {
			return from + k + len(mark)
		}
		return len(s)
	}
	quoted := func(from int) int { // from is just after the opening quote
		for from < len(s) {
			if s[from] == '\'' {
				if from+1 < len(s) && s[from+1] == '\'' {
					from += 2
					continue
				}
				return from + 1
			}
			from++
		}
		return len(s)
	}
	for i := 0; i < len(s); {
		c := s[i]
		rest := s[i:]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case strings.HasPrefix(rest, "--"):
			e := i + strings.IndexByte(rest+"\n", '\n')
			add(tNote, i, min(e, len(s)))
			i = e
		case strings.HasPrefix(rest, "/*"):
			e := until(i+2, "*/")
			add(tNote, i, e)
			i = e
		case c == '\'':
			e := quoted(i + 1)
			add(tText, i, e)
			i = e
		case c == '"':
			e := until(i+1, `"`)
			add(tWord, i, e)
			i = e
		case c >= '0' && c <= '9':
			e := i
			for e < len(s) && (s[e] >= '0' && s[e] <= '9' || s[e] == '.' && !strings.HasPrefix(s[e:], "..")) {
				e++
			}
			if e+1 < len(s) && (s[e] == 'e' || s[e] == 'E') {
				k := e + 1
				if s[k] == '-' || s[k] == '+' {
					k++
				}
				if k < len(s) && s[k] >= '0' && s[k] <= '9' {
					for k < len(s) && s[k] >= '0' && s[k] <= '9' {
						k++
					}
					e = k
				}
			}
			add(tNumber, i, e)
			i = e
		case c == ':':
			if strings.HasPrefix(rest, ":=") {
				add(tPunct, i, i+2)
				i += 2
				break
			}
			e := i + 1
			for e < len(s) {
				r, n := utf8.DecodeRuneInString(s[e:])
				if !isName(r) {
					break
				}
				e += n
			}
			if e == i+1 {
				add(tPunct, i, e)
			} else {
				add(tBind, i, e)
			}
			i = e
		case c == '/' && aloneOnLine(s, i):
			add(tSlash, i, i+1)
			i++
		default:
			r, n := utf8.DecodeRuneInString(rest)
			if !isName(r) {
				add(tPunct, i, i+n)
				i += n
				break
			}
			e := i
			for e < len(s) {
				r, n := utf8.DecodeRuneInString(s[e:])
				if !isName(r) {
					break
				}
				e += n
			}
			// q'[it's]' and n'text', nq'[text]'
			w := strings.ToUpper(s[i:e])
			if e < len(s) && s[e] == '\'' && (w == "Q" || w == "NQ" || w == "N") {
				if w == "N" {
					e = quoted(e + 1)
				} else if e+1 < len(s) {
					o, n := utf8.DecodeRuneInString(s[e+1:])
					shut := string(o)
					if k := strings.IndexRune("[{(<", o); k >= 0 {
						shut = "]})>"[k : k+1]
					}
					e = until(e+1+n, shut+"'")
				}
				add(tText, i, e)
			} else {
				add(tWord, i, e)
			}
			i = e
		}
	}
	return out
}

func aloneOnLine(s string, i int) bool {
	a := strings.LastIndexByte(s[:i], '\n') + 1
	b := strings.IndexByte(s[i:], '\n')
	if b < 0 {
		b = len(s)
	} else {
		b += i
	}
	return strings.TrimSpace(s[a:b]) == "/"
}

func code(ts []token) []token {
	var out []token
	for _, t := range ts {
		if t.kind != tNote {
			out = append(out, t)
		}
	}
	return out
}

// Statement is one piece of a script that Oracle runs in one go.
type Statement struct {
	Text  string `json:"text"`
	Start int    `json:"start"` // position in the script, in UTF-16 units like the editor
	End   int    `json:"end"`
	Line  int    `json:"line"`
	// Kind is query, change, block, ddl, end (commit, rollback), other or none.
	Kind  string   `json:"kind"`
	Verb  string   `json:"verb"`
	Binds []string `json:"binds"`
	Error string   `json:"error,omitempty"` // why it cannot be run
	Risk  string   `json:"risk,omitempty"`  // what the user should confirm
}

func word(ts []token, i int) string {
	if i < len(ts) && ts[i].kind == tWord {
		return ts[i].up
	}
	return ""
}

// isBlock tells whether the statement contains PL/SQL, so ; does not end it.
func isBlock(ts []token) bool {
	i := 0
	for i < len(ts) && ts[i].kind == tPunct && ts[i].up == "<" { // <<label>>
		for i < len(ts) && ts[i].up != ">" {
			i++
		}
		i += 2
	}
	switch word(ts, i) {
	case "DECLARE", "BEGIN":
		return true
	case "CREATE":
		for i++; i < len(ts) && i < 8; i++ {
			switch word(ts, i) {
			case "OR", "REPLACE", "EDITIONABLE", "NONEDITIONABLE", "AND", "RESOLVE", "COMPILE", "NOFORCE":
			case "FUNCTION", "PROCEDURE", "PACKAGE", "TRIGGER", "TYPE", "LIBRARY", "JAVA":
				return true
			default:
				return false
			}
		}
	}
	return false
}

// Commands of SQL*Plus. They end at the end of the line.
var plusIgnored = map[string]bool{"PROMPT": true, "REM": true, "REMARK": true, "SPOOL": true, "COLUMN": true, "COL": true, "TTITLE": true, "BTITLE": true, "CLEAR": true, "PAUSE": true, "WHENEVER": true, "TIMING": true, "SHOW": true, "EXIT": true, "QUIT": true, "BREAK": true}
var plusRefused = map[string]bool{"DEFINE": true, "UNDEFINE": true, "ACCEPT": true, "VARIABLE": true, "VAR": true, "PRINT": true, "CONNECT": true, "CONN": true, "HOST": true, "START": true, "COPY": true}

// Split divides a script the way SQL*Plus does: SQL ends with ; and PL/SQL
// ends with a line that holds only /.
func Split(s string) []Statement {
	all := scan(s)
	var out []Statement
	pos := newPositions(s)
	add := func(a, b int, ts []token, fix func(*Statement)) {
		st := Statement{Text: s[a:b], Start: pos.utf16(a), End: pos.utf16(b), Line: pos.line(a), Binds: []string{}}
		classify(&st, ts)
		if fix != nil {
			fix(&st)
		}
		out = append(out, st)
	}
	for i := 0; i < len(all); {
		if all[i].kind == tNote || all[i].kind == tSlash || all[i].up == ";" {
			i++ // a / after a finished statement would run it twice, so it is ignored
			continue
		}
		first := all[i]
		// SQL*Plus commands
		w, next := "", ""
		if first.kind == tWord {
			w = first.up
		}
		if i+1 < len(all) && all[i+1].kind == tWord {
			next = all[i+1].up
		}
		lineEnd := first.start + strings.IndexByte(s[first.start:]+"\n", '\n')
		lineEnd = min(lineEnd, len(s))
		plusSet := w == "SET" && next != "TRANSACTION" && next != "ROLE" && next != "CONSTRAINT" && next != "CONSTRAINTS"
		isExec := w == "EXEC" || w == "EXECUTE"
		isDesc := w == "DESC" || w == "DESCRIBE"
		if plusIgnored[w] || plusRefused[w] || plusSet || isExec || isDesc || first.up == "@" {
			text := strings.TrimRight(strings.TrimSpace(s[first.start:lineEnd]), ";")
			add(first.start, first.start+len(text), nil, func(st *Statement) {
				st.Verb = w
				switch {
				case isExec:
					st.Text = "begin " + strings.TrimSpace(text[len(w):]) + "; end;"
					classify(st, code(scan(st.Text)))
				case isDesc:
					st.Kind = "describe"
					st.Text = strings.TrimSpace(text[len(w):])
				case plusIgnored[w] || plusSet:
					st.Kind = "none"
				default:
					st.Kind = "other"
					st.Error = "This SQL*Plus command is not supported"
				}
			})
			for i < len(all) && all[i].start < lineEnd {
				i++
			}
			continue
		}
		j := i
		block := isBlock(code(all[i:min(len(all), i+40)]))
		for j < len(all) && all[j].kind != tSlash && (block || all[j].up != ";") {
			j++
		}
		ts := code(all[i:j])
		end := len(s)
		if len(ts) > 0 {
			end = ts[len(ts)-1].end
		}
		add(first.start, end, ts, nil)
		i = j
	}
	return out
}

func classify(st *Statement, ts []token) {
	if len(ts) == 0 {
		st.Kind = "none"
		return
	}
	k := 0
	for k < len(ts)-1 && ts[k].up == "(" {
		k++
	}
	st.Verb = word(ts, k)
	st.Kind = "other"
	top := func(name string) bool { // the word is there, outside parentheses
		depth := 0
		for _, t := range ts {
			switch {
			case t.up == "(" && t.kind == tPunct:
				depth++
			case t.up == ")" && t.kind == tPunct:
				depth--
			case depth == 0 && t.kind == tWord && t.up == name:
				return true
			}
		}
		return false
	}
	switch v := st.Verb; {
	case isBlock(ts):
		st.Kind = "block"
		if v == "CREATE" {
			st.Kind = "ddl"
		}
	case v == "SELECT" || v == "WITH":
		st.Kind = "query"
	case v == "INSERT" || v == "UPDATE" || v == "DELETE" || v == "MERGE":
		st.Kind = "change"
		if (v == "UPDATE" || v == "DELETE") && !top("WHERE") {
			st.Risk = v + " has no WHERE, so it changes every row of the table"
		}
	case v == "COMMIT" || v == "ROLLBACK":
		st.Kind = "end"
	case v == "CREATE", v == "ALTER" && word(ts, 1) != "SESSION", v == "DROP", v == "TRUNCATE", v == "RENAME", v == "GRANT",
		v == "REVOKE", v == "COMMENT", v == "ANALYZE", v == "AUDIT", v == "NOAUDIT", v == "PURGE", v == "FLASHBACK":
		st.Kind = "ddl"
		if v == "DROP" || v == "TRUNCATE" || v == "PURGE" {
			st.Risk = v + " cannot be rolled back"
		}
	}
	if st.Kind == "ddl" { // :new and :old in triggers are not binds
		return
	}
	seen := map[string]bool{}
	for _, t := range ts {
		if t.kind == tBind {
			n := strings.ToUpper(st.Text[t.start-ts[0].start+1 : t.end-ts[0].start])
			if !seen[n] {
				seen[n] = true
				st.Binds = append(st.Binds, n)
			}
		}
	}
}

// bindUses gives the bind names in the order Oracle expects their values.
// SQL wants a value for each use, PL/SQL one for each name.
func bindUses(text string, block bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range scan(text) {
		if t.kind != tBind {
			continue
		}
		n := strings.ToUpper(text[t.start+1 : t.end])
		if block && seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// editable finds the table of a plain "select * from table ..." and gives the
// same query with the row address added, so its rows can be edited.
func editable(text string) (owner, table, query string, ok bool) {
	ts := code(scan(text))
	if len(ts) < 4 || word(ts, 0) != "SELECT" || ts[1].up != "*" || word(ts, 2) != "FROM" || ts[3].kind != tWord {
		return
	}
	table = ts[3].up
	last := 3
	if len(ts) > 5 && ts[4].up == "." && ts[5].kind == tWord {
		owner, table, last = table, ts[5].up, 5
	}
	stops := map[string]bool{"WHERE": true, "ORDER": true}
	never := map[string]bool{"GROUP": true, "HAVING": true, "CONNECT": true, "START": true, "UNION": true, "INTERSECT": true, "MINUS": true, "JOIN": true, "INNER": true,
		"LEFT": true, "RIGHT": true, "FULL": true, "CROSS": true, "NATURAL": true, "PIVOT": true, "UNPIVOT": true, "MODEL": true, "AS": true, "FOR": true, "PARTITION": true, "SUBPARTITION": true, "SAMPLE": true, "VERSIONS": true, "FETCH": true, "OFFSET": true}
	name := text[ts[3].start:ts[last].end]
	alias := text[ts[last].start:ts[last].end]
	n := last + 1
	if n < len(ts) && ts[n].kind == tWord && !stops[ts[n].up] && !never[ts[n].up] {
		alias = text[ts[n].start:ts[n].end]
		n++
	}
	if n < len(ts) && !stops[word(ts, n)] {
		return
	}
	depth := 0
	for _, t := range ts[n:] {
		if t.kind == tPunct && t.up == "(" {
			depth++
		} else if t.kind == tPunct && t.up == ")" {
			depth--
		} else if depth == 0 && t.kind == tWord && never[t.up] {
			return
		}
	}
	strip := func(s string) string { return strings.Trim(s, `"`) }
	from := name
	if strings.ToUpper(alias) != table && alias != table {
		from += " " + alias
	}
	tail := ""
	if n < len(ts) {
		tail = " " + text[ts[n].start:]
	}
	return strip(owner), strip(table), "select " + alias + ".*, " + alias + ".rowid mtk_row from " + from + tail, true
}

// positions turns byte offsets into editor positions. Offsets must grow.
type positions struct {
	s              string
	at, u16, lines int
}

func newPositions(s string) *positions { return &positions{s: s, lines: 1} }

func (p *positions) move(b int) {
	if b < p.at {
		p.at, p.u16, p.lines = 0, 0, 1
	}
	for _, r := range p.s[p.at:b] {
		p.u16++
		if r > 0xFFFF {
			p.u16++
		}
		if r == '\n' {
			p.lines++
		}
	}
	p.at = b
}
func (p *positions) utf16(b int) int { p.move(b); return p.u16 }
func (p *positions) line(b int) int  { p.move(b); return p.lines }
