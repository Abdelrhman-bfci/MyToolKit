// Package groovy runs the small part of Groovy that SoapUI mock scripts use.
// Anything outside that part is reported as an error with its line number; it
// is never guessed.
package groovy

import (
	"fmt"
	"strings"
	"unicode"
)

// Error is a script problem at a known line.
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

func fail(line int, f string, a ...any) { panic(&Error{line, fmt.Sprintf(f, a...)}) }

type kind int

const (
	tEOF kind = iota
	tNL
	tIdent
	tNum
	tStr  // text, no interpolation
	tGStr // parts
	tOp
)

type gpart struct {
	text string
	code []token // nil for text
}

type token struct {
	k     kind
	s     string
	line  int
	parts []gpart
	space bool // whitespace before the token
}

// Longest first.
var ops = []string{
	">>>=", "<=>", "==~", "===", "!==", "**=", "...", "..<", "<<=", ">>=", ">>>", "?.", "?:", "?=", "*.", "=~", "==", "!=", "<=", ">=", "&&", "||", "++", "--",
	"+=", "-=", "*=", "/=", "%=", "**", "..", "->", "<<", "::", ".&",
	"+", "-", "*", "/", "%", "=", "<", ">", "!", "?", ":", ".", ",", ";", "(", ")", "[", "]", "{", "}", "&", "|", "^", "~", "@",
}

type lexer struct {
	src  []rune
	i    int
	line int
	out  []token
}

func lex(src string, line int) []token {
	l := &lexer{src: []rune(strings.ReplaceAll(src, "\r\n", "\n")), line: line}
	l.run()
	return l.out
}

func (l *lexer) at(o int) rune {
	if l.i+o < len(l.src) {
		return l.src[l.i+o]
	}
	return 0
}

func (l *lexer) has(s string) bool {
	r := []rune(s)
	return l.i+len(r) <= len(l.src) && string(l.src[l.i:l.i+len(r)]) == s
}

func isStart(c rune) bool { return c == '_' || c == '$' || unicode.IsLetter(c) }
func isPart(c rune) bool  { return isStart(c) || unicode.IsDigit(c) }

// valueBefore reports whether the previous token ends a value, in which case a
// "/" is a division and not the start of a regex.
func (l *lexer) valueBefore() bool {
	if len(l.out) == 0 {
		return false
	}
	t := l.out[len(l.out)-1]
	switch t.k {
	case tIdent:
		return t.s != "return" && t.s != "in" && t.s != "case"
	case tNum, tStr, tGStr:
		return true
	case tOp:
		return t.s == ")" || t.s == "]" || t.s == "}"
	}
	return false
}

func (l *lexer) run() {
	space := false
	add := func(t token) { t.space = space; space = false; l.out = append(l.out, t) }
	for l.i < len(l.src) {
		c, line := l.at(0), l.line
		switch {
		case c == '\n':
			add(token{k: tNL, line: line})
			l.line++
			l.i++
			space = true
		case unicode.IsSpace(c) || c == '\ufeff':
			l.i++
			space = true
		case c == '\\' && l.at(1) == '\n':
			l.i += 2
			l.line++
			space = true
		case l.has("//") || (l.i == 0 && l.has("#!")):
			for l.i < len(l.src) && l.at(0) != '\n' {
				l.i++
			}
		case l.has("/*"):
			l.i += 2
			for !l.has("*/") {
				if l.i >= len(l.src) {
					fail(line, "comment is not closed")
				}
				if l.at(0) == '\n' {
					l.line++
				}
				l.i++
			}
			l.i += 2
			space = true
		case l.has("'''"):
			l.i += 3
			add(l.str("'''", false, true))
		case l.has(`"""`):
			l.i += 3
			add(l.str(`"""`, true, true))
		case c == '\'':
			l.i++
			add(l.str("'", false, false))
		case c == '"':
			l.i++
			add(l.str(`"`, true, false))
		case c == '/' && !l.valueBefore():
			l.i++
			add(l.slashy())
		case unicode.IsDigit(c):
			add(l.num())
		case isStart(c):
			s := l.i
			for isPart(l.at(0)) {
				l.i++
			}
			add(token{k: tIdent, s: string(l.src[s:l.i]), line: line})
		default:
			op := ""
			for _, o := range ops {
				if l.has(o) {
					op = o
					break
				}
			}
			if op == "" {
				fail(line, "unexpected character %q", c)
			}
			l.i += len(op)
			add(token{k: tOp, s: op, line: line})
		}
	}
	add(token{k: tEOF, line: l.line})
}

func (l *lexer) num() token {
	s, line := l.i, l.line
	if l.at(0) == '0' && (l.at(1) == 'x' || l.at(1) == 'X' || l.at(1) == 'b' || l.at(1) == 'B') {
		l.i += 2
		for unicode.Is(unicode.ASCII_Hex_Digit, l.at(0)) || l.at(0) == '_' {
			l.i++
		}
	} else {
		dig := func() {
			for unicode.IsDigit(l.at(0)) || (l.at(0) == '_' && (unicode.IsDigit(l.at(1)) || l.at(1) == '_')) {
				l.i++
			}
		}
		dig()
		if l.at(0) == '.' && unicode.IsDigit(l.at(1)) {
			l.i++
			dig()
		}
		if e := l.at(0); (e == 'e' || e == 'E') && (unicode.IsDigit(l.at(1)) || ((l.at(1) == '-' || l.at(1) == '+') && unicode.IsDigit(l.at(2)))) {
			l.i += 2
			dig()
		}
	}
	if strings.ContainsRune("lLiIgGdDfF", l.at(0)) && l.at(0) != 0 {
		l.i++
	}
	if isPart(l.at(0)) {
		fail(line, "malformed number")
	}
	return token{k: tNum, s: strings.ReplaceAll(string(l.src[s:l.i]), "_", ""), line: line}
}

func (l *lexer) escape(sb *strings.Builder) {
	l.i++
	c := l.at(0)
	l.i++
	switch c {
	case 'n':
		sb.WriteByte('\n')
	case 't':
		sb.WriteByte('\t')
	case 'r':
		sb.WriteByte('\r')
	case 'b':
		sb.WriteByte('\b')
	case 'f':
		sb.WriteByte('\f')
	case '\n':
		l.line++
	case '\\', '\'', '"', '$':
		sb.WriteRune(c)
	case 'u':
		var v rune
		if _, err := fmt.Sscanf(string(l.src[l.i:min(l.i+4, len(l.src))]), "%04x", &v); err != nil {
			fail(l.line, "bad unicode escape")
		}
		l.i += 4
		sb.WriteRune(v)
	default:
		fail(l.line, "unsupported escape \\%c", c)
	}
}

func (l *lexer) str(end string, interp, multi bool) token {
	line := l.line
	var sb strings.Builder
	var parts []gpart
	flush := func() {
		if sb.Len() > 0 {
			parts = append(parts, gpart{text: sb.String()})
			sb.Reset()
		}
	}
	dyn := false
	for {
		if l.i >= len(l.src) || (!multi && l.at(0) == '\n') {
			fail(line, "text is not closed")
		}
		if l.has(end) {
			l.i += len(end)
			break
		}
		c := l.at(0)
		switch {
		case c == '\\':
			l.escape(&sb)
		case interp && c == '$' && (l.at(1) == '{' || (isStart(l.at(1)) && l.at(1) != '$')):
			flush()
			dyn = true
			parts = append(parts, gpart{code: l.interp()})
		default:
			if c == '\n' {
				l.line++
			}
			sb.WriteRune(c)
			l.i++
		}
	}
	if !dyn {
		return token{k: tStr, s: sb.String(), line: line}
	}
	flush()
	return token{k: tGStr, parts: parts, line: line}
}

// interp reads $name.prop or ${code} and leaves the position after it.
func (l *lexer) interp() []token {
	line := l.line
	l.i++
	if l.at(0) != '{' {
		s := l.i
		word := func() {
			for isPart(l.at(0)) && l.at(0) != '$' {
				l.i++
			}
		}
		word()
		for l.at(0) == '.' && isStart(l.at(1)) && l.at(1) != '$' {
			l.i++
			word()
		}
		return lex(string(l.src[s:l.i]), line)
	}
	l.i++
	s := l.i
	n := closeBrace(l.src, l.i)
	if n < 0 {
		fail(line, "${ is not closed")
	}
	l.i = n + 1
	code := string(l.src[s:n])
	l.line += strings.Count(code, "\n")
	return lex(code, line)
}

// closeBrace finds the } that matches an already opened {, skipping quotes.
func closeBrace(src []rune, i int) int {
	depth := 1
	var q rune
	for ; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\\' && q != 0:
			i++
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '\'' || c == '"':
			q = c
		case c == '{':
			depth++
		case c == '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (l *lexer) slashy() token {
	line := l.line
	var sb strings.Builder
	for l.at(0) != '/' {
		if l.i >= len(l.src) {
			fail(line, "regex is not closed")
		}
		if l.at(0) == '$' && (l.at(1) == '{' || isStart(l.at(1))) {
			fail(line, "values inside a /regex/ are not supported; use a quoted text")
		}
		if l.at(0) == '\\' && l.at(1) == '/' {
			l.i++
		}
		if l.at(0) == '\n' {
			l.line++
		}
		sb.WriteRune(l.at(0))
		l.i++
	}
	l.i++
	return token{k: tStr, s: sb.String(), line: line}
}
