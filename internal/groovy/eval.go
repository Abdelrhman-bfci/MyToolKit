package groovy

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

type scope struct {
	vars map[string]any
	up   *scope
}

type closure struct {
	c   *nClosure
	env *scope
}

type ctl int

const (
	cNone ctl = iota
	cBreak
	cCont
	cRet
)

type interp struct {
	ctx     context.Context
	globals *scope
	steps   int
	depth   int
}

// stop ends a script at once; try/catch in the script does not see it.
type stop struct{ err error }

// Run executes the program with the given variables and returns its result.
// Variables that the script sets without "def" are written back to vars.
func (p *Program) Run(ctx context.Context, vars map[string]any) (res any, err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case *Error:
			err = r
		case stop:
			err = r.err
		default:
			err = &Error{0, fmt.Sprintf("this script could not be run (%v)", r)}
		}
	}()
	in := &interp{ctx: ctx, globals: &scope{vars: vars}}
	for _, s := range p.body {
		if f, ok := s.(nFunc); ok {
			in.globals.vars[f.name] = &closure{f.fn, in.globals}
		}
	}
	res, _ = in.seq(p.body, &scope{vars: map[string]any{}, up: in.globals})
	return res, nil
}

func (in *interp) tick() {
	in.steps++
	if in.steps%512 == 0 {
		if e := in.ctx.Err(); e != nil {
			panic(stop{fmt.Errorf("the script was stopped because it ran too long")})
		}
	}
}

func (s *scope) find(n string) *scope {
	for ; s != nil; s = s.up {
		if _, ok := s.vars[n]; ok {
			return s
		}
	}
	return nil
}

func child(s *scope) *scope { return &scope{vars: map[string]any{}, up: s} }

func (in *interp) seq(xs []node, env *scope) (any, ctl) {
	var v any
	for _, x := range xs {
		var c ctl
		if v, c = in.exec(x, env); c != cNone {
			return v, c
		}
	}
	return v, cNone
}

func (in *interp) exec(n node, env *scope) (any, ctl) {
	in.tick()
	switch x := n.(type) {
	case nBlock:
		return in.seq(x.xs, child(env))
	case nSeq:
		return in.seq(x.xs, env)
	case nFunc:
		return nil, cNone
	case nDef:
		var v any
		if x.x != nil {
			v = in.eval(x.x, env)
		}
		if x.multi {
			l, ok := v.(*List)
			if !ok {
				fail(x.line, "expected a list on the right side")
			}
			for i, name := range x.names {
				env.vars[name] = nil
				if i < len(l.Xs) {
					env.vars[name] = l.Xs[i]
				}
			}
			return nil, cNone
		}
		env.vars[x.names[0]] = v
		return nil, cNone
	case nIf:
		if truth(in.eval(x.c, env)) {
			return in.exec(x.a, child(env))
		}
		if x.b != nil {
			return in.exec(x.b, child(env))
		}
		return nil, cNone
	case nWhile:
		for truth(in.eval(x.c, env)) {
			if v, c := in.exec(x.body, child(env)); c == cRet {
				return v, c
			} else if c == cBreak {
				break
			}
		}
		return nil, cNone
	case nForIn:
		for _, e := range items(x.line, in.eval(x.x, env)) {
			s := child(env)
			s.vars[x.name] = e
			if v, c := in.exec(x.body, s); c == cRet {
				return v, c
			} else if c == cBreak {
				break
			}
		}
		return nil, cNone
	case nForC:
		s := child(env)
		if x.init != nil {
			in.exec(x.init, s)
		}
		for x.cond == nil || truth(in.eval(x.cond, s)) {
			if v, c := in.exec(x.body, child(s)); c == cRet {
				return v, c
			} else if c == cBreak {
				break
			}
			if x.step != nil {
				in.eval(x.step, s)
			}
		}
		return nil, cNone
	case nReturn:
		if x.x == nil {
			return nil, cRet
		}
		return in.eval(x.x, env), cRet
	case nBreak:
		return nil, cBreak
	case nCont:
		return nil, cCont
	case nThrow:
		v := in.eval(x.x, env)
		msg := String(v)
		if h, ok := v.(*Host); ok {
			msg = String(h.Props["message"])
		}
		panic(&Error{x.line, msg})
	case nTry:
		return in.try(x, env)
	case nSwitch:
		v := in.eval(x.x, env)
		hit := -1
		for i, c := range x.cases {
			if c.x != nil && caseMatch(v, in.eval(c.x, env)) {
				hit = i
				break
			}
		}
		if hit < 0 {
			for i, c := range x.cases {
				if c.x == nil {
					hit = i
				}
			}
		}
		if hit < 0 {
			return nil, cNone
		}
		s := child(env)
		var r any
		for _, c := range x.cases[hit:] {
			v, k := in.seq(c.body, s)
			if k == cBreak {
				return nil, cNone
			}
			if k != cNone {
				return v, k
			}
			r = v
		}
		return r, cNone
	}
	return in.eval(n, env), cNone
}

func caseMatch(v, c any) bool {
	if l, ok := c.(*List); ok {
		for _, e := range l.Xs {
			if equal(v, e) {
				return true
			}
		}
		return false
	}
	return equal(v, c)
}

func (in *interp) try(x nTry, env *scope) (v any, c ctl) {
	if x.finally != nil {
		defer func() {
			r := recover()
			if s, ok := r.(stop); ok {
				panic(s)
			}
			if fv, fc := in.exec(x.finally, child(env)); fc != cNone {
				v, c = fv, fc
				return
			}
			if r != nil {
				panic(r)
			}
		}()
	}
	if x.catch == nil {
		return in.exec(x.body, env)
	}
	var err *Error
	func() {
		depth := in.depth
		defer func() {
			switch r := recover().(type) {
			case nil:
			case *Error:
				err, in.depth = r, depth
			default:
				panic(r)
			}
		}()
		v, c = in.exec(x.body, env)
	}()
	if err != nil {
		s := child(env)
		s.vars[x.name] = exception(err.Msg)
		return in.exec(x.catch, s)
	}
	return v, c
}

func exception(msg any) *Host {
	return &Host{Name: "Exception", Props: map[string]any{"message": msg}, Str: func() string { return "java.lang.Exception: " + String(msg) }}
}

// items lists what a loop goes over.
func items(line int, v any) []any {
	switch x := v.(type) {
	case nil:
		return nil
	case *List:
		return append([]any(nil), x.Xs...)
	case *Map:
		out := []any{}
		for _, k := range x.keys {
			out = append(out, entry(k, x.m[k]))
		}
		return out
	case string:
		out := []any{}
		for _, r := range x {
			out = append(out, string(r))
		}
		return out
	}
	fail(line, "cannot loop over %s", describe(v))
	return nil
}

func entry(k, v any) *Host {
	return &Host{Name: "Entry", Props: map[string]any{"key": k, "value": v}, Str: func() string { return String(k) + "=" + String(v) }}
}

// classPath gives the class name of "UUID" or "java.util.UUID".
func classPath(n node, env *scope) (string, bool) {
	switch x := n.(type) {
	case nVar:
		if env.find(x.name) != nil {
			return "", false
		}
		return x.name, true
	case nProp:
		if x.safe {
			return "", false
		}
		if s, ok := classPath(x.x, env); ok {
			return s + "." + x.name, true
		}
	}
	return "", false
}

func (in *interp) args(xs []node, env *scope) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = in.eval(x, env)
	}
	return out
}

func (in *interp) call(line int, c *closure, args []any) any {
	in.depth++
	if in.depth > 500 {
		panic(stop{fmt.Errorf("line %d: too many nested calls", line)})
	}
	s := child(c.env)
	ps := c.c.params
	if ps == nil {
		s.vars["it"] = nil
		if len(args) > 0 {
			s.vars["it"] = args[0]
		}
	} else {
		if len(args) == 1 && len(ps) > 1 {
			if l, ok := args[0].(*List); ok {
				args = l.Xs
			}
		}
		if len(args) != len(ps) {
			fail(line, "expected %d argument(s) but got %d", len(ps), len(args))
		}
		for i, p := range ps {
			s.vars[p] = args[i]
		}
	}
	v, _ := in.seq(c.c.body, s)
	in.depth--
	return v
}

func (in *interp) eval(n node, env *scope) any {
	in.tick()
	switch x := n.(type) {
	case nLit:
		return x.v
	case nParen:
		return in.eval(x.x, env)
	case nGStr:
		var sb strings.Builder
		for _, p := range x.parts {
			sb.WriteString(String(in.eval(p, env)))
		}
		return sb.String()
	case nVar:
		if s := env.find(x.name); s != nil {
			return s.vars[x.name]
		}
		fail(x.line, "unknown variable %q", x.name)
	case nProp:
		if c, ok := classPath(x.x, env); ok {
			if v, ok := staticProp(short(c), x.name); ok {
				return v
			}
			fail(x.line, "unknown name %q", c+"."+x.name)
		}
		v := in.eval(x.x, env)
		if v == nil && x.safe {
			return nil
		}
		return getProp(x.line, v, x.name)
	case nIndex:
		return getIndex(x.line, in.eval(x.x, env), in.eval(x.i, env))
	case nCall:
		return in.callNode(x, env)
	case nNew:
		return construct(x.line, short(x.cls), in.args(x.args, env))
	case nCast:
		v := in.eval(x.x, env)
		if _, ok := v.(string); ok && !x.as && x.typ != "String" && x.typ != "Object" && strings.ToLower(x.typ) != "boolean" {
			// Groovy turns (int)'5' into 53, the character code.
			fail(x.line, "(%s) on a text is not supported; use \"as %s\"", x.typ, x.typ)
		}
		return cast(x.line, x.typ, v)
	case nIs:
		return isType(x.line, x.typ, in.eval(x.x, env))
	case nTern:
		if truth(in.eval(x.c, env)) {
			return in.eval(x.a, env)
		}
		return in.eval(x.b, env)
	case nElvis:
		if v := in.eval(x.a, env); truth(v) {
			return v
		}
		return in.eval(x.b, env)
	case nUn:
		v := in.eval(x.x, env)
		if x.op == "!" {
			return !truth(v)
		}
		if !isNum(v) {
			fail(x.line, "expected a number but got %s", describe(v))
		}
		if x.op == "-" {
			if f, ok := v.(float64); ok {
				return -f
			}
			return arith(x.line, "-", int32(0), v)
		}
		return v
	case nBin:
		return in.bin(x, env)
	case nAssign:
		if x.op == "?" {
			if v := in.eval(x.l, env); truth(v) {
				return v
			}
			v := in.eval(x.r, env)
			in.assign(x.line, x.l, v, env)
			return v
		}
		var v any
		if x.op == "" {
			v = in.eval(x.r, env)
		} else {
			v = in.binOp(x.line, x.op, in.eval(x.l, env), in.eval(x.r, env))
		}
		in.assign(x.line, x.l, v, env)
		return v
	case nIncr:
		old := in.eval(x.x, env)
		if !isNum(old) {
			fail(x.line, "expected a number but got %s", describe(old))
		}
		v := arith(x.line, "+", old, int32(x.by))
		in.assign(x.line, x.x, v, env)
		if x.post {
			return old
		}
		return v
	case nList:
		return &List{Xs: in.args(x.xs, env)}
	case nMap:
		m := NewMap()
		for i, k := range x.k {
			if p, ok := k.(nParen); ok {
				k = p.x
			}
			m.Put(mapKey(0, in.eval(k, env)), in.eval(x.v[i], env))
		}
		return m
	case *nClosure:
		return &closure{x, env}
	}
	panic(&Error{0, fmt.Sprintf("%T cannot be used as a value", n)})
}

func mapKey(line int, k any) any {
	switch x := k.(type) {
	case nil, string, bool, int32, int64, float64:
		return k
	case *Dec:
		return x.String()
	}
	fail(line, "%s cannot be a map key", describe(k))
	return nil
}

func (in *interp) assign(line int, l node, v any, env *scope) {
	switch t := l.(type) {
	case nVar:
		if s := env.find(t.name); s != nil {
			s.vars[t.name] = v
			return
		}
		in.globals.vars[t.name] = v
	case nProp:
		o := in.eval(t.x, env)
		if o == nil && t.safe {
			return
		}
		switch h := o.(type) {
		case *Map:
			h.Put(t.name, v)
			return
		case *Host:
			if h.Open || h.Props[t.name] != nil {
				h.Props[t.name] = v
				return
			}
			if f := h.Funcs["set"+capital(t.name)]; f != nil {
				f([]any{v})
				return
			}
		}
		fail(line, "cannot set %q on %s", t.name, describe(o))
	case nIndex:
		o, i := in.eval(t.x, env), in.eval(t.i, env)
		switch h := o.(type) {
		case *Map:
			h.Put(mapKey(line, i), v)
			return
		case *List:
			k := int(toLong(line, i))
			if k < 0 {
				k += len(h.Xs)
			}
			if k < 0 || k > 100000 || h.Array && k >= len(h.Xs) {
				fail(line, "index %d is out of range", k)
			}
			for len(h.Xs) <= k {
				h.Xs = append(h.Xs, nil)
			}
			h.Xs[k] = v
			return
		case *Host:
			if h.SetIndex != nil {
				h.SetIndex(i, v)
				return
			}
			if s, ok := i.(string); ok && h.Open {
				h.Props[s] = v
				return
			}
		}
		fail(line, "cannot set an entry on %s", describe(o))
	default:
		fail(line, "cannot assign to this expression")
	}
}

func (in *interp) bin(x nBin, env *scope) any {
	switch x.op {
	case "&&":
		return truth(in.eval(x.a, env)) && truth(in.eval(x.b, env))
	case "||":
		return truth(in.eval(x.a, env)) || truth(in.eval(x.b, env))
	}
	return in.binOp(x.line, x.op, in.eval(x.a, env), in.eval(x.b, env))
}

func compileRe(line int, s string) *regexp.Regexp {
	re, err := regexp.Compile(s)
	if err != nil {
		fail(line, "this regular expression is not supported: %v", err)
	}
	return re
}

func (in *interp) binOp(line int, op string, a, b any) any {
	switch op {
	case "==":
		return equal(a, b)
	case "!=":
		return !equal(a, b)
	case "<":
		return compare(line, a, b) < 0
	case "<=":
		return compare(line, a, b) <= 0
	case ">":
		return compare(line, a, b) > 0
	case ">=":
		return compare(line, a, b) >= 0
	case "<=>":
		return int32(compare(line, a, b))
	case "in":
		switch y := b.(type) {
		case *Map:
			_, ok := y.Get(a)
			return ok
		case *List:
			return caseMatch(a, y)
		}
		fail(line, "\"in\" needs a list or a map")
	case "==~":
		return compileRe(line, "^(?:"+String(b)+")$").MatchString(String(a))
	case "=~":
		return matcher(line, compileRe(line, String(b)), String(a))
	case "..", "..<":
		lo, hi := toLong(line, a), toLong(line, b)
		d := int64(1)
		if hi < lo {
			d = -1
		}
		if op == "..<" {
			if lo == hi {
				return &List{Xs: []any{}}
			}
			hi -= d
		}
		if (hi-lo)*d > 1000000 {
			fail(line, "the range is too large")
		}
		l := &List{Xs: []any{}, Array: true, rng: fmt.Sprintf("%d%s%d", lo, op, toLong(line, b))}
		for i := lo; i != hi+d; i += d {
			l.Xs = append(l.Xs, int32(i))
		}
		return l
	case "<<":
		switch h := a.(type) {
		case *List:
			h.Xs = append(h.Xs, b)
			return h
		case *Host:
			if f := h.Funcs["append"]; f != nil {
				return f([]any{b})
			}
		}
		fail(line, "\"<<\" is not supported on %s", describe(a))
	case "**":
		if !isNum(a) || !isNum(b) {
			break
		}
		r := math.Pow(toFloat(a), toFloat(b))
		_, i1 := a.(int32)
		e, i2 := b.(int32)
		if i1 && i2 && e >= 0 {
			if math.Abs(r) > math.MaxInt32 {
				fail(line, "the result of ** is too large")
			}
			return int32(r)
		}
		if _, d := a.(*Dec); d {
			fail(line, "** is not supported for decimal numbers")
		}
		return r
	case "+", "-", "*", "/", "%":
		if isNum(a) && isNum(b) {
			return arith(line, op, a, b)
		}
		if op == "+" {
			_, s1 := a.(string)
			_, s2 := b.(string)
			if l, ok := a.(*List); ok && !s2 {
				out := &List{Xs: append([]any(nil), l.Xs...)}
				if m, ok := b.(*List); ok {
					out.Xs = append(out.Xs, m.Xs...)
				} else {
					out.Xs = append(out.Xs, b)
				}
				return out
			}
			if s1 || s2 {
				return String(a) + String(b)
			}
		}
		if s, ok := a.(string); ok && op == "-" {
			return strings.Replace(s, String(b), "", 1)
		}
		if s, ok := a.(string); ok && op == "*" && isNum(b) {
			n := toLong(line, b)
			if n < 0 || n*int64(len(s)) > 50_000_000 {
				fail(line, "cannot repeat a text %d times", n)
			}
			return strings.Repeat(s, int(n))
		}
	}
	fail(line, "operator %q does not work on %s and %s", op, describe(a), describe(b))
	return nil
}

func matcher(line int, re *regexp.Regexp, s string) any {
	all := re.FindAllStringSubmatch(s, -1)
	l := &List{}
	for _, m := range all {
		if len(m) == 1 {
			l.Xs = append(l.Xs, m[0])
			continue
		}
		g := &List{}
		for _, x := range m {
			g.Xs = append(g.Xs, x)
		}
		l.Xs = append(l.Xs, g)
	}
	return l
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func lower(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func getProp(line int, v any, name string) any {
	switch x := v.(type) {
	case nil:
		fail(line, "cannot read %q because the value before it is null", name)
	case *Map:
		r, _ := x.Get(name)
		return r
	case *Host:
		if r, ok := x.Props[name]; ok {
			return r
		}
		if f := x.Funcs["get"+capital(name)]; f != nil {
			return f(nil)
		}
		if x.Open {
			return nil
		}
	case *List:
		if name == "length" && x.Array {
			return int32(len(x.Xs))
		}
		out := &List{}
		for _, e := range x.Xs {
			if e != nil {
				out.Xs = append(out.Xs, getProp(line, e, name))
			}
		}
		return out
	}
	fail(line, "%q is not supported on %s", name, describe(v))
	return nil
}

func getIndex(line int, v, i any) any {
	switch x := v.(type) {
	case nil:
		fail(line, "cannot read an entry because the value before [ is null")
	case *Map:
		r, _ := x.Get(mapKey(line, i))
		return r
	case *Host:
		if x.Index != nil {
			return x.Index(i)
		}
		if s, ok := i.(string); ok {
			return getProp(line, v, s)
		}
	case *List:
		if r, ok := i.(*List); ok {
			out := &List{}
			for _, e := range r.Xs {
				out.Xs = append(out.Xs, getIndex(line, v, e))
			}
			return out
		}
		k := int(toLong(line, i))
		if k < 0 {
			k += len(x.Xs)
		}
		if k < 0 || k >= len(x.Xs) {
			if x.Array || k < 0 {
				fail(line, "index %d is out of range", k)
			}
			return nil
		}
		return x.Xs[k]
	case string:
		rs := []rune(x)
		at := func(e any) string {
			k := int(toLong(line, e))
			if k < 0 {
				k += len(rs)
			}
			if k < 0 || k >= len(rs) {
				fail(line, "position %d is outside the text", k)
			}
			return string(rs[k])
		}
		if r, ok := i.(*List); ok {
			var sb strings.Builder
			for _, e := range r.Xs {
				sb.WriteString(at(e))
			}
			return sb.String()
		}
		return at(i)
	}
	fail(line, "[ ] is not supported on %s", describe(v))
	return nil
}

func (in *interp) sleep(ms int64) {
	select {
	case <-time.After(time.Duration(max(0, ms)) * time.Millisecond):
	case <-in.ctx.Done():
		panic(stop{fmt.Errorf("the script was stopped because it ran too long")})
	}
}

func (in *interp) callNode(x nCall, env *scope) any {
	if x.x == nil {
		if s := env.find(x.name); s != nil {
			if c, ok := s.vars[x.name].(*closure); ok {
				return in.call(x.line, c, in.args(x.args, env))
			}
			fail(x.line, "%q is not a function", x.name)
		}
		args := in.args(x.args, env)
		switch {
		case x.name == "sleep" && len(args) == 1:
			in.sleep(toLong(x.line, args[0]))
			return nil
		case (x.name == "println" || x.name == "print") && len(args) <= 1:
			if s := env.find("log"); s != nil {
				if h, ok := s.vars["log"].(*Host); ok && len(args) == 1 {
					h.Funcs["info"](args)
				}
			}
			return nil
		}
		fail(x.line, "function %q is not supported", x.name)
	}
	if c, ok := classPath(x.x, env); ok {
		if short(c) == "Thread" && x.name == "sleep" && len(x.args) == 1 {
			in.sleep(toLong(x.line, in.eval(x.args[0], env)))
			return nil
		}
		return staticCall(x.line, short(c), x.name, in.args(x.args, env))
	}
	v := in.eval(x.x, env)
	if v == nil && x.safe {
		return nil
	}
	return in.method(x.line, v, x.name, in.args(x.args, env))
}
