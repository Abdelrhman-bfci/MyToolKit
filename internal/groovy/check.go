package groovy

import (
	"context"
	"reflect"
	"sort"
	"strings"
)

// Check reads a script without running it and lists what is not supported.
func Check(src string) []*Error {
	p, err := Parse(src)
	if err != nil {
		if e, ok := err.(*Error); ok {
			return []*Error{e}
		}
		return []*Error{{0, err.Error()}}
	}
	defs := map[string]bool{"sleep": true, "println": true, "print": true}
	var calls []nCall
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		case reflect.Struct:
			switch v.Type() {
			case reflect.TypeOf(nCall{}):
				calls = append(calls, nCall{line: int(v.Field(0).Int()), name: v.Field(2).String()})
				if v.Field(1).IsNil() {
					calls[len(calls)-1].safe = true // marks a bare call
				}
			case reflect.TypeOf(nFunc{}):
				defs[v.Field(0).String()] = true
			case reflect.TypeOf(nDef{}):
				for i := 0; i < v.Field(1).Len(); i++ {
					defs[v.Field(1).Index(i).String()] = true
				}
			case reflect.TypeOf(Dec{}):
				return
			}
			for i := 0; i < v.NumField(); i++ {
				walk(v.Field(i))
			}
		}
	}
	walk(reflect.ValueOf(p.body))
	var out []*Error
	for _, c := range calls {
		if c.safe && !defs[c.name] {
			out = append(out, &Error{c.line, "function \"" + c.name + "\" is not supported"})
		} else if !c.safe && !knownMethods[c.name] && !defs[c.name] {
			out = append(out, &Error{c.line, c.name + "() is not supported"})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

// Expander fills ${name} and ${=code} placeholders in a text.
type Expander struct {
	Ctx context.Context
	// Lookup finds a plain name. A missing name becomes an empty text.
	Lookup func(name string) (any, bool)
	// Vars are visible to ${=code}.
	Vars map[string]any
	// Escape, when set, is applied to every inserted value.
	Escape func(string) string
	// Missing is called for each name that was not found.
	Missing func(name string)
}

// Expand returns the filled text. A failing ${=code} is an error.
func (e *Expander) Expand(s string) (string, error) { return e.expand(s, 0) }

func (e *Expander) expand(s string, depth int) (string, error) {
	if !strings.Contains(s, "${") || depth > 8 {
		return s, nil
	}
	var sb strings.Builder
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			break
		}
		if i > 0 && s[i-1] == '$' { // $${x} is a literal ${x}
			sb.WriteString(s[:i-1] + "${")
			s = s[i+2:]
			continue
		}
		rs := []rune(s[i+2:])
		n := closeBrace(rs, 0)
		if n < 0 {
			break
		}
		name := string(rs[:n])
		sb.WriteString(s[:i])
		s = string(rs[n+1:])
		var v any
		if code, ok := strings.CutPrefix(name, "="); ok {
			p, err := Parse(code)
			if err != nil {
				return "", placeholderErr(name, err)
			}
			vars := map[string]any{}
			for k, x := range e.Vars {
				vars[k] = x
			}
			if v, err = p.Run(e.Ctx, vars); err != nil {
				return "", placeholderErr(name, err)
			}
		} else if x, ok := e.Lookup(name); ok && x != nil {
			t, err := e.expand(String(x), depth+1)
			if err != nil {
				return "", err
			}
			v = t
		} else {
			if e.Missing != nil {
				e.Missing(name)
			}
			continue // SoapUI writes nothing for an unknown name
		}
		t := String(v)
		if e.Escape != nil {
			t = e.Escape(t)
		}
		sb.WriteString(t)
	}
	sb.WriteString(s)
	return sb.String(), nil
}

func placeholderErr(name string, err error) error {
	msg := err.Error()
	if e, ok := err.(*Error); ok {
		msg = e.Msg
	}
	return &Error{0, "in ${" + name + "}: " + msg}
}
