// Package ai asks questions to an AI service and keeps real values out of them.
package ai

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"mytoolkit/internal/oracle"
)

// Mask replaces real values with HIDDEN_1, HIDDEN_2 and so on. The values stay
// in memory on this PC and are put back in the answer.
type Mask struct {
	vals []string
	by   map[string]int
	skip map[int]bool // numbers that the user's own text already uses
}

func NewMask() *Mask { return &Mask{by: map[string]int{}, skip: map[int]bool{}} }

// Copy is for a preview, which must not change the conversation.
func (m *Mask) Copy() *Mask {
	return &Mask{vals: slices.Clone(m.vals), by: maps.Clone(m.by), skip: maps.Clone(m.skip)}
}

func (m *Mask) Count() int { return len(m.by) }

var token = regexp.MustCompile(`HIDDEN_(\d{1,6})`)

func (m *Mask) name(v string) string {
	i, ok := m.by[v]
	if !ok {
		for m.vals = append(m.vals, v); m.skip[len(m.vals)]; {
			m.vals[len(m.vals)-1] = ""
			m.vals = append(m.vals, v)
		}
		i = len(m.vals)
		m.by[v] = i
	}
	return fmt.Sprintf("HIDDEN_%d", i)
}

func (m *Mask) avoid(text string) {
	for _, t := range token.FindAllStringSubmatch(text, -1) {
		if n, _ := strconv.Atoi(t[1]); n > len(m.vals) {
			m.skip[n] = true
		}
	}
}

// Show puts the real values back.
func (m *Mask) Show(text string) string {
	return token.ReplaceAllStringFunc(text, func(t string) string {
		n, _ := strconv.Atoi(t[len("HIDDEN_"):])
		if n < 1 || n > len(m.vals) || m.skip[n] {
			return t
		}
		return m.vals[n-1]
	})
}

var dateFormat = regexp.MustCompile(`^(?:YYYY|YY|RRRR|RR|MM|MON|MONTH|DD|DAY|DY|HH24|HH12|HH|MI|SS|FF[1-9]?|AM|PM|TZH|TZM|TZR|IW|IYYY|WW|Q|D|J|T|FM|[-/:., "])+$`)

// SQL hides text literals, long numbers and values in comments. Names stay.
func (m *Mask) SQL(sql string) string {
	m.avoid(sql)
	var b strings.Builder
	at := 0
	for _, p := range oracle.Values(sql) {
		b.WriteString(sql[at:p.Start])
		at = p.End
		s := sql[p.Start:p.End]
		switch p.Kind {
		case "note":
			b.WriteString(m.Text(s))
		case "number":
			if digits(s) >= 6 {
				s = m.name(s)
			}
			b.WriteString(s)
		case "text":
			from, to := strings.IndexByte(s, '\'')+1, len(s)
			q := strings.ContainsAny(s[:from-1], "qQ")
			if q && from < to {
				_, n := utf8.DecodeRuneInString(s[from:])
				from += n
			}
			if to > from && s[to-1] == '\'' {
				to--
				if _, n := utf8.DecodeLastRuneInString(s[from:to]); q && to-n >= from {
					to -= n
				}
			}
			b.WriteString(s[:from] + m.literal(s[from:to]) + s[to:])
		}
	}
	b.WriteString(sql[at:])
	return b.String()
}

func (m *Mask) literal(v string) string {
	core := strings.Trim(v, "%")
	if utf8.RuneCountInString(core) < 2 || dateFormat.MatchString(strings.ToUpper(core)) {
		return v
	}
	if token.FindString(core) == core {
		return v // hidden already
	}
	i := strings.Index(v, core)
	return v[:i] + m.name(core) + v[i+len(core):]
}

func digits(s string) (n int) {
	for _, r := range s {
		if unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

var (
	quoted = regexp.MustCompile(`'[^'\n]+'`)
	email  = regexp.MustCompile(`[\p{L}\p{Nd}._%+-]+@[\p{L}\p{Nd}-]+(?:\.[\p{L}\p{Nd}-]+)+`)
	long   = regexp.MustCompile(`\+?\p{Nd}(?:[ -]?\p{Nd}){5,}`)
	isDate = regexp.MustCompile(`^\d{4}-\d\d-\d\d$`)
)

// Text hides quoted values, e-mail addresses and long numbers in normal text,
// and values that were hidden before.
func (m *Mask) Text(s string) string {
	m.avoid(s)
	s = m.each(s, quoted, func(v string) string { return "'" + m.literal(v[1:len(v)-1]) + "'" })
	s = email.ReplaceAllStringFunc(m.known(s), m.name)
	return m.numbers(s)
}

// Error is Text for a message of Oracle. PL/SQL messages put names in quotes,
// and those are needed to explain the error.
func (m *Mask) Error(s string) string {
	if strings.Contains(s, "PLS-") {
		m.avoid(s)
		return m.numbers(email.ReplaceAllStringFunc(m.known(s), m.name))
	}
	return m.Text(s)
}

func (m *Mask) numbers(s string) string {
	return m.each(s, long, func(v string) string {
		if isDate.MatchString(v) {
			return v
		}
		return m.name(v)
	})
}

// known hides values from before, also where they have no quotes.
func (m *Mask) known(s string) string {
	vs := slices.SortedFunc(maps.Keys(m.by), func(a, b string) int { return len(b) - len(a) })
	for _, v := range vs {
		if utf8.RuneCountInString(v) >= 4 {
			s = m.each(s, regexp.MustCompile(regexp.QuoteMeta(v)), m.name)
		}
	}
	return s
}

// each replaces the matches that are not part of a longer word.
func (m *Mask) each(s string, re *regexp.Regexp, f func(string) string) string {
	var b strings.Builder
	at := 0
	for _, x := range re.FindAllStringIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:x[0]])
		after, _ := utf8.DecodeRuneInString(s[x[1]:])
		if inWord(before) || inWord(after) {
			continue
		}
		b.WriteString(s[at:x[0]] + f(s[x[0]:x[1]]))
		at = x[1]
	}
	return b.String() + s[at:]
}

func inWord(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$' || r == '#')
}
