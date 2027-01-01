package groovy

import (
	"fmt"
	"strings"
)

type node interface{}

type (
	nLit  struct{ v any }
	nGStr struct{ parts []node }
	nVar  struct {
		line int
		name string
	}
	nProp struct { // a.name
		line int
		x    node
		name string
		safe bool
	}
	nIndex struct {
		line int
		x, i node
	}
	nCall struct { // x may be nil for a bare call
		line int
		x    node
		name string
		args []node
		safe bool
	}
	nNew struct {
		line int
		cls  string
		args []node
	}
	nCast struct {
		line int
		typ  string
		x    node
		as   bool // "x as int", not "(int) x"
	}
	nIs struct {
		line int
		typ  string
		x    node
	}
	nBin struct {
		line int
		op   string
		a, b node
	}
	nUn struct {
		line int
		op   string
		x    node
	}
	nTern   struct{ c, a, b node }
	nElvis  struct{ a, b node }
	nAssign struct {
		line int
		op   string
		l, r node
	}
	nIncr struct {
		line int
		x    node
		by   int64
		post bool
	}
	nList    struct{ xs []node }
	nMap     struct{ k, v []node }
	nClosure struct {
		params []string
		body   []node
	}
	nDef struct {
		line  int
		names []string
		x     node
		multi bool
	}
	nIf    struct{ c, a, b node }
	nWhile struct{ c, body node }
	nForIn struct {
		line int
		name string
		x    node
		body node
	}
	nForC   struct{ init, cond, step, body node }
	nBlock  struct{ xs []node }
	nReturn struct{ x node }
	nBreak  struct{}
	nCont   struct{}
	nThrow  struct {
		line int
		x    node
	}
	nTry struct {
		body    node
		name    string
		catch   node
		finally node
	}
	nSwitch struct {
		line  int
		x     node
		cases []nCase
	}
	nCase struct {
		x    node // nil for default
		body []node
	}
	nFunc struct {
		name string
		fn   *nClosure
	}
)

type parser struct {
	t []token
	i int
}

// Program is a parsed script, safe to run from several goroutines.
type Program struct {
	body []node
}

// Parse checks a script. The error, if any, is an *Error with the line.
func Parse(src string) (p *Program, err error) {
	defer catch(&err)
	ps := &parser{t: lex(src, 1)}
	return &Program{body: ps.block(tEOF, "")}, nil
}

func catch(err *error) {
	switch r := recover().(type) {
	case nil:
	case *Error:
		*err = r
	default:
		*err = &Error{0, fmt.Sprintf("this script could not be read (%v)", r)}
	}
}

func (p *parser) cur() token { return p.t[p.i] }
func (p *parser) peek(o int) token {
	if p.i+o < len(p.t) {
		return p.t[p.i+o]
	}
	return p.t[len(p.t)-1]
}
func (p *parser) next() token {
	t := p.t[p.i]
	if p.i < len(p.t)-1 {
		p.i++
	}
	return t
}
func (p *parser) is(op string) bool { t := p.cur(); return t.k == tOp && t.s == op }
func (p *parser) word(w string) bool {
	t := p.cur()
	return t.k == tIdent && t.s == w
}
func (p *parser) nl() {
	for p.cur().k == tNL {
		p.i++
	}
}
func (p *parser) accept(op string) bool {
	if p.is(op) {
		p.next()
		return true
	}
	return false
}
func (p *parser) expect(op string) {
	if !p.accept(op) {
		fail(p.cur().line, "expected %q but found %s", op, p.cur().show())
	}
}
func (t token) show() string {
	switch t.k {
	case tEOF:
		return "the end of the script"
	case tNL:
		return "the end of the line"
	case tStr, tGStr:
		return "a text"
	}
	return `"` + t.s + `"`
}
func (p *parser) ident() string {
	t := p.next()
	if t.k != tIdent {
		fail(t.line, "expected a name but found %s", t.show())
	}
	return t.s
}

func (p *parser) block(endK kind, endOp string) []node {
	out := []node{}
	for {
		for p.cur().k == tNL || p.is(";") {
			p.next()
		}
		if p.cur().k == endK && (endK != tOp || p.cur().s == endOp) {
			return out
		}
		if p.cur().k == tEOF {
			fail(p.cur().line, "a block is not closed; missing %q", endOp)
		}
		if n := p.stmt(); n != nil {
			out = append(out, n)
		}
		if t := p.cur(); t.k != tNL && t.k != tEOF && !p.is(";") && !p.is("}") {
			fail(t.line, "unexpected %s", t.show())
		}
	}
}

func (p *parser) braces() node {
	p.nl()
	if p.accept("{") {
		b := p.block(tOp, "}")
		p.expect("}")
		return nBlock{b}
	}
	return p.stmt()
}

func (p *parser) paren() node {
	p.expect("(")
	p.nl()
	e := p.expr()
	p.nl()
	p.expect(")")
	return e
}

var notSupported = map[string]bool{"class": true, "interface": true, "enum": true, "trait": true, "synchronized": true, "goto": true, "package": true, "do": true, "assert": true}

func (p *parser) stmt() node {
	t := p.cur()
	if t.k == tOp && t.s == "@" {
		fail(t.line, "annotations are not supported")
	}
	if t.k == tOp && t.s == "{" {
		p.next()
		b := p.block(tOp, "}")
		p.expect("}")
		return nBlock{b}
	}
	if t.k == tIdent {
		if notSupported[t.s] {
			fail(t.line, "%q is not supported", t.s)
		}
		switch t.s {
		case "import":
			p.next()
			if p.word("static") {
				fail(t.line, "static import is not supported")
			}
			for p.cur().k != tNL && p.cur().k != tEOF && !p.is(";") {
				p.next()
			}
			return nil
		case "if":
			p.next()
			c := p.paren()
			a := p.braces()
			save := p.i
			for p.cur().k == tNL || p.is(";") {
				p.next()
			}
			if p.word("else") {
				p.next()
				return nIf{c, a, p.braces()}
			}
			p.i = save
			return nIf{c, a, nil}
		case "while":
			p.next()
			c := p.paren()
			return nWhile{c, p.braces()}
		case "for":
			return p.forStmt()
		case "return":
			p.next()
			if k := p.cur(); k.k == tNL || k.k == tEOF || p.is(";") || p.is("}") {
				return nReturn{nil}
			}
			return nReturn{p.expr()}
		case "break":
			p.next()
			return nBreak{}
		case "continue":
			p.next()
			return nCont{}
		case "throw":
			p.next()
			return nThrow{t.line, p.expr()}
		case "try":
			return p.tryStmt()
		case "switch":
			return p.switchStmt()
		case "def", "final", "var":
			p.next()
			if p.word("def") {
				p.next()
			}
			return p.decl()
		}
		if t.s != "new" && p.typedDecl() {
			return p.decl()
		}
	}
	return p.command(p.expr())
}

// command supports calls without parentheses, such as: log.info "text"
func (p *parser) command(e node) node {
	t := p.cur()
	ok := t.k == tStr || t.k == tGStr || t.k == tNum || t.k == tIdent && t.s != "in" && t.s != "as" && t.s != "instanceof" && t.s != "else"
	if !ok {
		return e
	}
	read := func() []node {
		args := []node{p.expr()}
		for p.accept(",") {
			p.nl()
			args = append(args, p.expr())
		}
		return args
	}
	switch x := e.(type) {
	case nVar:
		return nCall{line: x.line, name: x.name, args: read()}
	case nProp:
		return nCall{line: x.line, x: x.x, name: x.name, args: read(), safe: x.safe}
	}
	return e
}

// typedDecl recognises "String x", "java.util.List<String> x" and "int[] x",
// and moves past the type when it matches.
func (p *parser) typedDecl() bool {
	save := p.i
	p.next()
	for p.is(".") && p.peek(1).k == tIdent {
		p.next()
		p.next()
	}
	if p.is("<") {
		d := 0
		for {
			t := p.next()
			if t.k == tOp && t.s == "<" {
				d++
			} else if t.k == tOp && strings.Trim(t.s, ">") == "" {
				d -= len(t.s)
			} else if t.k != tIdent && !(t.k == tOp && (t.s == "," || t.s == "." || t.s == "?")) {
				p.i = save
				return false
			}
			if d <= 0 {
				break
			}
		}
	}
	for p.is("[") && p.peek(1).k == tOp && p.peek(1).s == "]" {
		p.next()
		p.next()
	}
	if n, a := p.cur(), p.peek(1); n.k == tIdent && n.s != "in" && n.s != "as" && n.s != "instanceof" &&
		(a.k == tNL || a.k == tEOF || a.k == tOp && (a.s == "=" || a.s == ";" || a.s == "," || a.s == "(" && !a.space)) {
		// "log.info x" style commands have a dot before the last name and no "=".
		if p.i >= 2 && p.t[p.i-2].k == tOp && p.t[p.i-2].s == "." && !(a.k == tOp && a.s == "=") {
			p.i = save
			return false
		}
		return true
	}
	p.i = save
	return false
}

func (p *parser) decl() node {
	line := p.cur().line
	if p.accept("(") { // def (a, b) = ...
		d := nDef{line: line, multi: true}
		for {
			d.names = append(d.names, p.ident())
			if !p.accept(",") {
				break
			}
		}
		p.expect(")")
		p.expect("=")
		p.nl()
		d.x = p.expr()
		return d
	}
	p.typedDecl() // final String x, def String x
	var out []node
	for {
		name := p.ident()
		if p.is("(") {
			p.next()
			fn := &nClosure{params: p.params(")")}
			p.nl()
			p.expect("{")
			fn.body = p.block(tOp, "}")
			p.expect("}")
			return nFunc{name, fn}
		}
		d := nDef{line: line, names: []string{name}}
		if p.accept("=") {
			p.nl()
			d.x = p.expr()
		}
		out = append(out, d)
		if !p.accept(",") {
			break
		}
		p.nl()
	}
	if len(out) == 1 {
		return out[0]
	}
	return nSeq{out}
}

type nSeq struct{ xs []node }

// params reads "a, String b" up to and including end.
func (p *parser) params(end string) []string {
	out := []string{}
	p.nl()
	for !p.is(end) {
		name := p.ident()
		for p.cur().k == tIdent || p.is(".") {
			p.accept(".")
			name = p.ident()
		}
		if p.is("=") {
			fail(p.cur().line, "default parameter values are not supported")
		}
		out = append(out, name)
		p.nl()
		if !p.accept(",") {
			break
		}
		p.nl()
	}
	p.expect(end)
	return out
}

func (p *parser) forStmt() node {
	line := p.next().line
	p.expect("(")
	p.nl()
	save := p.i
	if p.word("def") || p.word("var") || p.word("final") {
		p.next()
	}
	for p.cur().k == tIdent && (p.peek(1).k == tIdent && p.peek(1).s != "in") {
		p.next()
	}
	if p.cur().k == tIdent {
		name := p.next().s
		if p.word("in") || p.is(":") {
			p.next()
			x := p.expr()
			p.nl()
			p.expect(")")
			return nForIn{line, name, x, p.braces()}
		}
	}
	p.i = save
	var f nForC
	if !p.is(";") {
		f.init = p.stmt()
	}
	p.expect(";")
	if !p.is(";") {
		f.cond = p.expr()
	}
	p.expect(";")
	if !p.is(")") {
		f.step = p.expr()
	}
	p.expect(")")
	f.body = p.braces()
	return f
}

func (p *parser) tryStmt() node {
	line := p.next().line
	n := nTry{body: p.braces()}
	save := p.i
	p.nl()
	if p.word("catch") {
		p.next()
		p.expect("(")
		typ, dotted := "", false
		n.name = p.ident()
		for !p.is(")") {
			if p.is("|") {
				fail(line, "catch with several types is not supported")
			}
			if p.accept(".") {
				dotted = true
			}
			typ, n.name = n.name, p.ident()
		}
		p.expect(")")
		_ = dotted
		if typ != "" && typ != "Exception" && typ != "Throwable" {
			fail(line, "catch of %s is not supported; use Exception", typ)
		}
		n.catch = p.braces()
		save = p.i
		p.nl()
		if p.word("catch") {
			fail(p.cur().line, "more than one catch is not supported")
		}
	}
	if p.word("finally") {
		p.next()
		n.finally = p.braces()
		return n
	}
	p.i = save
	return n
}

func (p *parser) switchStmt() node {
	n := nSwitch{line: p.next().line}
	n.x = p.paren()
	p.nl()
	p.expect("{")
	p.nl()
	for !p.is("}") {
		c := nCase{}
		if p.word("case") {
			p.next()
			c.x = p.expr()
		} else if p.word("default") {
			p.next()
		} else {
			fail(p.cur().line, "expected case or default")
		}
		p.expect(":")
		for {
			for p.cur().k == tNL || p.is(";") {
				p.next()
			}
			if p.word("case") || p.word("default") || p.is("}") {
				break
			}
			if s := p.stmt(); s != nil {
				c.body = append(c.body, s)
			}
		}
		n.cases = append(n.cases, c)
	}
	p.expect("}")
	return n
}

// ---- expressions

func (p *parser) expr() node {
	l := p.ternary()
	t := p.cur()
	if t.k == tOp {
		switch t.s {
		case "=", "+=", "-=", "*=", "/=", "%=", "**=", "<<=", "?=":
			switch l.(type) {
			case nVar, nProp, nIndex:
			default:
				fail(t.line, "cannot assign to this expression")
			}
			p.next()
			p.nl()
			return nAssign{t.line, strings.TrimSuffix(t.s, "="), l, p.expr()}
		}
	}
	return l
}

// more reports whether the next line continues the expression with op.
func (p *parser) more(ops ...string) bool {
	save := p.i
	p.nl()
	for _, o := range ops {
		if p.is(o) {
			return true
		}
	}
	p.i = save
	return false
}

func (p *parser) ternary() node {
	c := p.binary(0)
	if p.more("?") {
		p.next()
		p.nl()
		a := p.expr()
		p.nl()
		p.expect(":")
		p.nl()
		return nTern{c, a, p.expr()}
	}
	if p.more("?:") {
		p.next()
		p.nl()
		return nElvis{c, p.ternary()}
	}
	return c
}

var levels = [][]string{
	{"||"}, {"&&"}, {"|"}, {"^"}, {"&"},
	{"==", "!=", "<=>", "=~", "==~", "===", "!=="},
	{"<", "<=", ">", ">=", "in", "as", "instanceof"},
	{"..", "..<", "<<", ">>", ">>>"},
	{"+", "-"}, {"*", "/", "%"},
}

func (p *parser) binary(lv int) node {
	if lv == len(levels) {
		return p.unary()
	}
	l := p.binary(lv + 1)
	for {
		// || and && may start the next line; others must end the previous one.
		if lv < 2 {
			p.more(levels[lv]...)
		}
		t := p.cur()
		hit := false
		if t.k == tOp || t.k == tIdent {
			for _, o := range levels[lv] {
				hit = hit || t.s == o
			}
		}
		if !hit {
			return l
		}
		p.next()
		p.nl()
		switch t.s {
		case "|", "^", "&", ">>", ">>>", "===", "!==":
			fail(t.line, "operator %q is not supported", t.s)
		case "as":
			l = nCast{t.line, p.typeName(), l, true}
		case "instanceof":
			l = nIs{t.line, p.typeName(), l}
		default:
			l = nBin{t.line, t.s, l, p.binary(lv + 1)}
		}
	}
}

func (p *parser) typeName() string {
	n := p.ident()
	for p.is(".") && p.peek(1).k == tIdent {
		p.next()
		n += "." + p.ident()
	}
	if p.is("[") && p.peek(1).s == "]" {
		p.next()
		p.next()
		n += "[]"
	}
	return n
}

var castTypes = map[string]bool{"int": true, "Integer": true, "long": true, "Long": true, "double": true, "Double": true, "float": true, "Float": true, "String": true, "boolean": true, "Boolean": true, "BigDecimal": true, "List": true, "Map": true, "Object": true}

func (p *parser) unary() node {
	t := p.cur()
	if t.k == tOp {
		switch t.s {
		case "!":
			p.next()
			return nUn{t.line, "!", p.unary()}
		case "-", "+":
			p.next()
			return nUn{t.line, t.s, p.unary()}
		case "++", "--":
			p.next()
			by := int64(1)
			if t.s == "--" {
				by = -1
			}
			return nIncr{t.line, p.unary(), by, false}
		case "~":
			fail(t.line, "operator \"~\" is not supported")
		case "(":
			if a, b := p.peek(1), p.peek(2); a.k == tIdent && castTypes[a.s] && b.k == tOp && b.s == ")" {
				if c := p.peek(3); c.k != tNL && c.k != tEOF && !(c.k == tOp && c.s != "(" && c.s != "-" && c.s != "[") {
					p.i += 3
					return nCast{t.line, a.s, p.unary(), false}
				}
			}
		}
	}
	x := p.postfix()
	if t := p.cur(); p.is("**") {
		p.next()
		p.nl()
		return nBin{t.line, "**", x, p.unary()}
	}
	return x
}

func (p *parser) args() []node {
	out := []node{}
	var m nMap
	p.nl()
	for !p.is(")") {
		if t := p.cur(); (t.k == tIdent || t.k == tStr) && p.peek(1).k == tOp && p.peek(1).s == ":" {
			fail(t.line, "named arguments are not supported")
		}
		if p.is("*") {
			fail(p.cur().line, "spread arguments are not supported")
		}
		out = append(out, p.expr())
		p.nl()
		if !p.accept(",") {
			break
		}
		p.nl()
	}
	_ = m
	p.expect(")")
	return out
}

func (p *parser) postfix() node {
	x := p.primary()
	for {
		t := p.cur()
		if t.k == tNL { // a leading . or ?. continues the chain
			if !p.more(".", "?.") {
				return x
			}
			t = p.cur()
		}
		if t.k != tOp {
			return x
		}
		switch t.s {
		case ".", "?.":
			p.next()
			p.nl()
			n := p.next()
			if n.k != tIdent && n.k != tStr {
				fail(n.line, "expected a name after %q", t.s)
			}
			if p.is("(") && !p.cur().space {
				p.next()
				c := nCall{line: n.line, x: x, name: n.s, args: p.args(), safe: t.s == "?."}
				if p.is("{") {
					c.args = append(c.args, p.closure())
				}
				x = c
			} else if p.is("{") {
				x = nCall{line: n.line, x: x, name: n.s, args: []node{p.closure()}, safe: t.s == "?."}
			} else {
				x = nProp{n.line, x, n.s, t.s == "?."}
			}
		case "*.", ".&", "::":
			fail(t.line, "operator %q is not supported", t.s)
		case "[":
			if t.space && p.i > 0 && p.t[p.i-1].k == tNL {
				return x
			}
			p.next()
			p.nl()
			i := p.expr()
			p.nl()
			if p.is(",") {
				fail(t.line, "several indexes are not supported")
			}
			p.expect("]")
			x = nIndex{t.line, x, i}
		case "(":
			v, ok := x.(nVar)
			if !ok {
				fail(t.line, "this call is not supported")
			}
			p.next()
			c := nCall{line: v.line, name: v.name, args: p.args()}
			if p.is("{") {
				c.args = append(c.args, p.closure())
			}
			x = c
		case "++", "--":
			p.next()
			by := int64(1)
			if t.s == "--" {
				by = -1
			}
			x = nIncr{t.line, x, by, true}
		default:
			return x
		}
	}
}

func (p *parser) closure() node {
	p.expect("{")
	c := &nClosure{}
	// Look for "->" at this depth to know whether there are parameters.
	d, has := 0, false
	for j := p.i; j < len(p.t); j++ {
		t := p.t[j]
		if t.k != tOp {
			continue
		}
		if t.s == "->" && d == 0 {
			has = true
			break
		}
		if t.s == "{" || t.s == "(" || t.s == "[" {
			d++
		}
		if t.s == "}" || t.s == ")" || t.s == "]" {
			if d--; d < 0 {
				break
			}
		}
	}
	if has {
		c.params = p.params("->")
	}
	c.body = p.block(tOp, "}")
	p.expect("}")
	return c
}

func (p *parser) primary() node {
	t := p.next()
	switch t.k {
	case tNum:
		return nLit{number(t.s, t.line)}
	case tStr:
		return nLit{t.s}
	case tGStr:
		g := nGStr{}
		for _, q := range t.parts {
			if q.code == nil {
				g.parts = append(g.parts, nLit{q.text})
				continue
			}
			sub := &parser{t: q.code}
			sub.nl()
			if sub.cur().k == tEOF {
				g.parts = append(g.parts, nLit{""})
				continue
			}
			e := sub.expr()
			sub.nl()
			if sub.cur().k != tEOF {
				fail(sub.cur().line, "unexpected %s inside ${ }", sub.cur().show())
			}
			g.parts = append(g.parts, e)
		}
		return g
	case tIdent:
		switch t.s {
		case "true":
			return nLit{true}
		case "false":
			return nLit{false}
		case "null":
			return nLit{nil}
		case "new":
			cls := p.typeName()
			if p.is("<") {
				for !p.accept(">") {
					if p.next().k == tEOF {
						fail(t.line, "type is not closed")
					}
				}
			}
			p.expect("(")
			n := nNew{t.line, cls, p.args()}
			if !knownClass[short(cls)] {
				fail(t.line, "class %s is not supported", cls)
			}
			return n
		}
		if notSupported[t.s] {
			fail(t.line, "%q is not supported", t.s)
		}
		return nVar{t.line, t.s}
	case tOp:
		switch t.s {
		case "(":
			p.nl()
			e := p.expr()
			p.nl()
			p.expect(")")
			return nParen{e}
		case "{":
			p.i--
			return p.closure()
		case "[":
			return p.listOrMap()
		}
	}
	fail(t.line, "unexpected %s", t.show())
	return nil
}

type nParen struct{ x node }

func (p *parser) listOrMap() node {
	p.nl()
	if p.is(":") {
		p.next()
		p.nl()
		p.expect("]")
		return nMap{}
	}
	var l nList
	var m nMap
	for !p.is("]") {
		var k node
		if t := p.cur(); t.k == tIdent && p.peek(1).k == tOp && p.peek(1).s == ":" {
			p.next()
			k = nLit{t.s}
		} else {
			k = p.expr()
		}
		p.nl()
		if p.accept(":") {
			p.nl()
			m.k = append(m.k, k)
			m.v = append(m.v, p.expr())
		} else {
			l.xs = append(l.xs, k)
		}
		p.nl()
		if !p.accept(",") {
			break
		}
		p.nl()
	}
	line := p.cur().line
	p.expect("]")
	if len(m.k) > 0 && len(l.xs) > 0 {
		fail(line, "list and map entries are mixed")
	}
	if len(m.k) > 0 {
		return m
	}
	return l
}

func short(cls string) string { return cls[strings.LastIndex(cls, ".")+1:] }
