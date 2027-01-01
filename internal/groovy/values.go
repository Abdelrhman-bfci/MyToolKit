package groovy

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Script values are: nil, bool, string, int32 (Integer), int64 (Long),
// float64 (Double), *Dec (BigDecimal), *List, *Map, *closure and *Host.

// Dec is Java's BigDecimal: unscaled * 10^-scale.
type Dec struct {
	u     *big.Int
	scale int
}

type List struct {
	Xs    []any
	Array bool   // a Java array; prints the same but cannot grow
	rng   string // how a range prints, such as 1..3
}

type Map struct {
	keys []any
	m    map[any]any
}

func NewMap() *Map { return &Map{m: map[any]any{}} }
func (m *Map) Get(k any) (any, bool) {
	v, ok := m.m[k]
	return v, ok
}
func (m *Map) Put(k, v any) {
	if _, ok := m.m[k]; !ok {
		m.keys = append(m.keys, k)
	}
	m.m[k] = v
}
func (m *Map) remove(k any) any {
	v, ok := m.m[k]
	if ok {
		delete(m.m, k)
		for i, x := range m.keys {
			if x == k {
				m.keys = append(m.keys[:i:i], m.keys[i+1:]...)
				break
			}
		}
	}
	return v
}

// Host is an object given to the script by the program.
type Host struct {
	Name  string
	Props map[string]any
	Funcs map[string]func(args []any) any
	// Index and SetIndex handle host[key]; both may be nil.
	Index    func(key any) any
	SetIndex func(key, v any)
	// Open lets the script read missing properties (as null) and add new ones.
	Open bool
	Str  func() string
}

var ten = big.NewInt(10)

func pow10(n int) *big.Int { return new(big.Int).Exp(ten, big.NewInt(int64(n)), nil) }

func parseDec(s string) (*Dec, bool) {
	exp := 0
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		e, err := strconv.Atoi(s[i+1:])
		if err != nil || e > 10000 || e < -10000 {
			return nil, false
		}
		exp, s = e, s[:i]
	}
	sc := 0
	if i := strings.IndexByte(s, '.'); i >= 0 {
		sc = len(s) - i - 1
		s = s[:i] + s[i+1:]
	}
	u, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, false
	}
	return &Dec{u, sc - exp}, true
}

func (d *Dec) rat() *big.Rat {
	if d.scale >= 0 {
		return new(big.Rat).SetFrac(d.u, pow10(d.scale))
	}
	return new(big.Rat).SetInt(new(big.Int).Mul(d.u, pow10(-d.scale)))
}
func (d *Dec) float() float64 { f, _ := d.rat().Float64(); return f }
func (d *Dec) digits() int    { return len(new(big.Int).Abs(d.u).String()) }

// String follows BigDecimal.toString.
func (d *Dec) String() string {
	s := new(big.Int).Abs(d.u).String()
	neg := ""
	if d.u.Sign() < 0 {
		neg = "-"
	}
	adj := -d.scale + len(s) - 1
	if d.scale == 0 {
		return neg + s
	}
	if d.scale > 0 && adj >= -6 {
		if len(s) <= d.scale {
			s = strings.Repeat("0", d.scale-len(s)+1) + s
		}
		return neg + s[:len(s)-d.scale] + "." + s[len(s)-d.scale:]
	}
	if len(s) > 1 {
		s = s[:1] + "." + s[1:]
	}
	return fmt.Sprintf("%s%sE%+d", neg, s, adj)
}

// roundTo turns r into a Dec with the given scale, rounding half up.
func roundTo(r *big.Rat, scale int) *Dec {
	x := new(big.Rat).Set(r)
	if scale >= 0 {
		x.Mul(x, new(big.Rat).SetInt(pow10(scale)))
	} else {
		x.Quo(x, new(big.Rat).SetInt(pow10(-scale)))
	}
	neg := x.Sign() < 0
	x.Abs(x)
	n := new(big.Int).Mul(x.Num(), big.NewInt(2))
	n.Add(n, x.Denom())
	n.Quo(n, new(big.Int).Mul(x.Denom(), big.NewInt(2)))
	if neg {
		n.Neg(n)
	}
	return &Dec{n, scale}
}

func rescale(d *Dec, s int) *big.Int { return new(big.Int).Mul(d.u, pow10(s-d.scale)) }

func decDiv(line int, a, b *Dec) *Dec {
	if b.u.Sign() == 0 {
		fail(line, "division by zero")
	}
	q := new(big.Rat).Quo(a.rat(), b.rat())
	pref := a.scale - b.scale
	den, twos, fives := new(big.Int).Set(q.Denom()), 0, 0
	for _, f := range []struct {
		n int64
		c *int
	}{{2, &twos}, {5, &fives}} {
		m := new(big.Int)
		for {
			t, r := new(big.Int).QuoRem(den, big.NewInt(f.n), m)
			if r.Sign() != 0 {
				break
			}
			den = t
			*f.c++
		}
	}
	if den.Cmp(big.NewInt(1)) == 0 {
		s := max(twos, fives, pref)
		d := roundTo(q, s)
		for d.scale > pref && d.u.Sign() != 0 {
			t, r := new(big.Int).QuoRem(d.u, ten, new(big.Int))
			if r.Sign() != 0 {
				break
			}
			d = &Dec{t, d.scale - 1}
		}
		return d
	}
	prec := max(a.digits(), b.digits()) + 10
	// The number of digits before the decimal point decides the scale.
	abs := new(big.Rat).Abs(q)
	mag := 0
	for abs.Cmp(new(big.Rat).SetInt64(1)) < 0 {
		abs.Mul(abs, new(big.Rat).SetInt64(10))
		mag--
	}
	for abs.Cmp(new(big.Rat).SetInt64(10)) >= 0 {
		abs.Quo(abs, new(big.Rat).SetInt64(10))
		mag++
	}
	r := roundTo(q, prec-mag-1)
	if lim := max(a.scale, b.scale, 10); r.scale > lim {
		r = roundTo(r.rat(), lim)
	}
	return r
}

func number(s string, line int) any {
	last := s[len(s)-1]
	hex := len(s) > 1 && (s[1] == 'x' || s[1] == 'X')
	body := s
	switch {
	case last == 'l' || last == 'L':
		if n, err := strconv.ParseInt(s[:len(s)-1], 0, 64); err == nil {
			return n
		}
		fail(line, "malformed number %s", s)
	case last == 'g' || last == 'G':
		body = s[:len(s)-1]
		if d, ok := parseDec(body); ok && strings.ContainsAny(body, ".eE") {
			return d
		}
		fail(line, "BigInteger numbers are not supported")
	case !hex && (last == 'd' || last == 'D' || last == 'f' || last == 'F'):
		bits := 64
		if last == 'f' || last == 'F' {
			fail(line, "Float numbers are not supported; use a double")
		}
		f, err := strconv.ParseFloat(s[:len(s)-1], bits)
		if err != nil {
			fail(line, "malformed number %s", s)
		}
		return f
	case last == 'i' || last == 'I':
		body = s[:len(s)-1]
	}
	if !hex && strings.ContainsAny(body, ".eE") {
		d, ok := parseDec(body)
		if !ok {
			fail(line, "malformed number %s", s)
		}
		return d
	}
	n, err := strconv.ParseInt(body, 0, 64)
	if err != nil {
		fail(line, "number %s is too large or malformed", s)
	}
	if n >= math.MinInt32 && n <= math.MaxInt32 {
		return int32(n)
	}
	return n
}

func isNum(v any) bool {
	switch v.(type) {
	case int32, int64, float64, *Dec:
		return true
	}
	return false
}

func toDec(v any) *Dec {
	switch x := v.(type) {
	case int32:
		return &Dec{big.NewInt(int64(x)), 0}
	case int64:
		return &Dec{big.NewInt(x), 0}
	case *Dec:
		return x
	case float64:
		d, _ := parseDec(javaDouble(x))
		return d
	}
	return nil
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case float64:
		return x
	case *Dec:
		return x.float()
	}
	return math.NaN()
}

func toLong(line int, v any) int64 {
	switch x := v.(type) {
	case int32:
		return int64(x)
	case int64:
		return x
	case float64:
		if math.IsNaN(x) {
			return 0
		}
		if x >= math.MaxInt64 {
			return math.MaxInt64
		}
		if x <= math.MinInt64 {
			return math.MinInt64
		}
		return int64(x)
	case *Dec:
		r := x.rat()
		return new(big.Int).Quo(r.Num(), r.Denom()).Int64()
	}
	fail(line, "expected a number but got %s", describe(v))
	return 0
}

func toInt(line int, v any) int32 {
	if f, ok := v.(float64); ok {
		if math.IsNaN(f) {
			return 0
		}
		return int32(max(math.MinInt32, min(math.MaxInt32, f)))
	}
	return int32(toLong(line, v))
}

// javaDouble follows Double.toString.
func javaDouble(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	if a := math.Abs(f); a >= 1e-3 && a < 1e7 {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	m, e, _ := strings.Cut(s, "e")
	if !strings.Contains(m, ".") {
		m += ".0"
	}
	n, _ := strconv.Atoi(e)
	return m + "E" + strconv.Itoa(n)
}

func describe(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return "a text"
	case bool:
		return "a boolean"
	case *List:
		return "a list"
	case *Map:
		return "a map"
	case *closure:
		return "a closure"
	case *Host:
		return x.Name
	}
	return "a number"
}

// String gives the text Groovy would print for a value.
func String(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int32:
		return strconv.Itoa(int(x))
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return javaDouble(x)
	case *Dec:
		return x.String()
	case *List:
		if x.rng != "" {
			return x.rng
		}
		ss := make([]string, len(x.Xs))
		for i, e := range x.Xs {
			ss[i] = String(e)
		}
		return "[" + strings.Join(ss, ", ") + "]"
	case *Map:
		if len(x.keys) == 0 {
			return "[:]"
		}
		ss := make([]string, len(x.keys))
		for i, k := range x.keys {
			ss[i] = String(k) + ":" + String(x.m[k])
		}
		return "[" + strings.Join(ss, ", ") + "]"
	case *Host:
		if x.Str != nil {
			return x.Str()
		}
		return x.Name
	}
	return "closure"
}

func truth(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int32, int64, float64, *Dec:
		return toFloat(x) != 0
	case *List:
		return len(x.Xs) > 0
	case *Map:
		return len(x.keys) > 0
	}
	return true
}

func equal(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if isNum(a) && isNum(b) {
		return cmpNum(a, b) == 0
	}
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case *List:
		y, ok := b.(*List)
		if !ok || len(x.Xs) != len(y.Xs) {
			return false
		}
		for i := range x.Xs {
			if !equal(x.Xs[i], y.Xs[i]) {
				return false
			}
		}
		return true
	case *Map:
		y, ok := b.(*Map)
		if !ok || len(x.keys) != len(y.keys) {
			return false
		}
		for k, v := range x.m {
			if w, ok := y.m[k]; !ok || !equal(v, w) {
				return false
			}
		}
		return true
	}
	return a == b
}

func cmpNum(a, b any) int {
	_, fa := a.(float64)
	_, fb := b.(float64)
	if fa || fb {
		x, y := toFloat(a), toFloat(b)
		if x < y {
			return -1
		} else if x > y {
			return 1
		}
		return 0
	}
	return toDec(a).rat().Cmp(toDec(b).rat())
}

func compare(line int, a, b any) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	case isNum(a) && isNum(b):
		return cmpNum(a, b)
	}
	x, ok1 := a.(string)
	y, ok2 := b.(string)
	if ok1 && ok2 {
		return strings.Compare(x, y)
	}
	fail(line, "cannot compare %s with %s", describe(a), describe(b))
	return 0
}

func arith(line int, op string, a, b any) any {
	_, fa := a.(float64)
	_, fb := b.(float64)
	if fa || fb {
		x, y := toFloat(a), toFloat(b)
		switch op {
		case "+":
			return x + y
		case "-":
			return x - y
		case "*":
			return x * y
		case "/":
			return x / y
		case "%":
			return math.Mod(x, y)
		}
	}
	_, da := a.(*Dec)
	_, db := b.(*Dec)
	if da || db || op == "/" {
		x, y := toDec(a), toDec(b)
		s := max(x.scale, y.scale)
		switch op {
		case "+":
			return &Dec{new(big.Int).Add(rescale(x, s), rescale(y, s)), s}
		case "-":
			return &Dec{new(big.Int).Sub(rescale(x, s), rescale(y, s)), s}
		case "*":
			return &Dec{new(big.Int).Mul(x.u, y.u), x.scale + y.scale}
		case "/":
			return decDiv(line, x, y)
		}
		fail(line, "operator %q is not supported for decimal numbers", op)
	}
	x, y := toLong(line, a), toLong(line, b)
	var r int64
	switch op {
	case "+":
		r = x + y
	case "-":
		r = x - y
	case "*":
		r = x * y
	case "%":
		if y == 0 {
			fail(line, "division by zero")
		}
		r = x % y
	}
	_, ia := a.(int32)
	_, ib := b.(int32)
	if ia && ib {
		return int32(r)
	}
	return r
}
