package groovy

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	mrand "math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

var knownClass = map[string]bool{
	"Random": true, "Date": true, "SimpleDateFormat": true, "XmlHolder": true, "GroovyUtils": true, "JsonSlurper": true,
	"StringBuilder": true, "StringBuffer": true, "ArrayList": true, "LinkedList": true, "HashMap": true, "LinkedHashMap": true,
	"TreeMap": false, "Exception": true, "RuntimeException": true, "String": true, "BigDecimal": true,
}

// knownMethods is used to warn at import time, before a script runs.
var knownMethods = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`toString equals hashCode size length isEmpty contains startsWith endsWith indexOf lastIndexOf substring
		trim toUpperCase toLowerCase replace replaceAll replaceFirst split tokenize concat equalsIgnoreCase matches charAt padLeft padRight
		reverse capitalize toInteger toLong toDouble toBigDecimal isNumber isInteger isLong intValue longValue doubleValue intdiv abs
		join each eachWithIndex collect find findAll any every first last sort sum max min unique count add addAll remove get getAt put putAll
		putAt containsKey containsValue keySet values entrySet getKey getValue nextInt nextLong nextDouble nextBoolean format parse getTime
		setTimeZone append info debug warn error trace getXmlHolder getNodeValue getNodeValues setNodeValue getXml getPrettyXml
		declareNamespace getDomNode parseText call getMessage printStackTrace getProperty setProperty hasProperty compareTo setScale
		getRequestContent getRequestHeaders getPath getRequest getMethod getQueryString getHeader getParameter getRequestURI getContext
		getName getMockOperation getMockService getPropertyValue setPropertyValue getProject getPort getProtocol getRemoteAddr getContentType
		randomUUID random round floor ceil currentTimeMillis nanoTime valueOf parseInt parseLong parseDouble sleep println print getBytes
		encodeBase64 decodeBase64 plus minus times times upto step eachLine readLines normalize stripIndent expand findIndexOf groupBy
		collectEntries take drop flatten pow sqrt nextGaussian getContentLength getHeaderNames isBlank`) {
		knownMethods[s] = true
	}
}

func argc(line int, name string, args []any, lo, hi int) {
	if len(args) < lo || len(args) > hi {
		fail(line, "%s does not accept %d argument(s)", name, len(args))
	}
}

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func staticProp(cls, name string) (any, bool) {
	switch cls + "." + name {
	case "Math.PI":
		return math.Pi, true
	case "Math.E":
		return math.E, true
	case "Integer.MAX_VALUE":
		return int32(math.MaxInt32), true
	case "Integer.MIN_VALUE":
		return int32(math.MinInt32), true
	case "Long.MAX_VALUE":
		return int64(math.MaxInt64), true
	}
	return nil, false
}

func staticCall(line int, cls, name string, args []any) any {
	q := cls + "." + name
	need := func(n int) { argc(line, q, args, n, n) }
	num := func(i int) any {
		if !isNum(args[i]) {
			fail(line, "%s needs a number but got %s", q, describe(args[i]))
		}
		return args[i]
	}
	switch q {
	case "UUID.randomUUID":
		need(0)
		return uuid()
	case "Math.random":
		need(0)
		return mrand.Float64()
	case "Math.round":
		need(1)
		return toLong(line, math.Floor(toFloat(num(0))+0.5))
	case "Math.floor":
		need(1)
		return math.Floor(toFloat(num(0)))
	case "Math.ceil":
		need(1)
		return math.Ceil(toFloat(num(0)))
	case "Math.sqrt":
		need(1)
		return math.Sqrt(toFloat(num(0)))
	case "Math.pow":
		need(2)
		return math.Pow(toFloat(num(0)), toFloat(num(1)))
	case "Math.abs":
		need(1)
		if cmpNum(num(0), int32(0)) < 0 {
			return arith(line, "-", int32(0), args[0])
		}
		return args[0]
	case "Math.max", "Math.min":
		need(2)
		a, b := num(0), num(1)
		_, da := a.(*Dec)
		_, db := b.(*Dec)
		_, fa := a.(float64)
		_, fb := b.(float64)
		_, la := a.(int64)
		_, lb := b.(int64)
		r := a
		if (cmpNum(b, a) > 0) == (name == "max") {
			r = b
		}
		switch {
		case da || db || fa || fb:
			return toFloat(r)
		case la || lb:
			return toLong(line, r)
		}
		return r
	case "System.currentTimeMillis":
		need(0)
		return time.Now().UnixMilli()
	case "System.nanoTime":
		need(0)
		return time.Now().UnixNano()
	case "String.valueOf":
		need(1)
		return String(args[0])
	case "String.format":
		if len(args) == 0 {
			break
		}
		f, ok := args[0].(string)
		if !ok {
			break
		}
		return format(line, f, args[1:])
	case "Integer.parseInt", "Integer.valueOf":
		need(1)
		return parseInt(line, String(args[0]), 32)
	case "Long.parseLong", "Long.valueOf":
		need(1)
		return parseInt(line, String(args[0]), 64)
	case "Double.parseDouble", "Double.valueOf":
		need(1)
		return parseDouble(line, String(args[0]))
	case "Integer.toString", "Long.toString":
		need(1)
		return String(args[0])
	}
	fail(line, "%s is not supported", q)
	return nil
}

func parseInt(line int, s string, bits int) any {
	n, err := strconv.ParseInt(s, 10, bits)
	if err != nil {
		fail(line, "For input string: %q", s)
	}
	if bits == 32 {
		return int32(n)
	}
	return n
}

func parseDouble(line int, s string) any {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		fail(line, "For input string: %q", s)
	}
	return f
}

// format supports the common String.format codes.
func format(line int, f string, args []any) string {
	var sb strings.Builder
	n := 0
	for i := 0; i < len(f); i++ {
		if f[i] != '%' {
			sb.WriteByte(f[i])
			continue
		}
		j := i + 1
		for j < len(f) && strings.IndexByte("-+0 ,.123456789", f[j]) >= 0 {
			j++
		}
		if j >= len(f) {
			fail(line, "the format text ends inside a %% code")
		}
		spec, c := f[i:j], f[j]
		i = j
		if c == '%' {
			sb.WriteByte('%')
			continue
		}
		if c == 'n' {
			sb.WriteString("\r\n")
			continue
		}
		if strings.Contains(spec, ",") {
			fail(line, "the \",\" format flag is not supported")
		}
		if n >= len(args) {
			fail(line, "the format needs more values")
		}
		v := args[n]
		n++
		switch c {
		case 's':
			fmt.Fprintf(&sb, spec+"s", String(v))
		case 'd', 'x', 'X':
			switch v.(type) {
			case int32, int64:
			default:
				fail(line, "%%%c needs a whole number but got %s", c, describe(v))
			}
			fmt.Fprintf(&sb, spec+string(c), toLong(line, v))
		case 'f':
			switch v.(type) {
			case float64, *Dec:
			default:
				fail(line, "%%f needs a decimal number but got %s", describe(v))
			}
			w, prec := strings.TrimPrefix(spec, "%"), 6
			if a, b, ok := strings.Cut(w, "."); ok {
				w = a
				prec, _ = strconv.Atoi(b)
			}
			t := roundTo(toDec(v).rat(), prec).String()
			if strings.ContainsAny(w, "+ 0") && strings.Trim(w, "123456789") != "" {
				fmt.Fprintf(&sb, spec+"f", toFloat(v))
			} else {
				fmt.Fprintf(&sb, "%"+w+"s", t)
			}
		default:
			fail(line, "format code %%%c is not supported", c)
		}
	}
	return sb.String()
}

func cast(line int, typ string, v any) any {
	switch short(typ) {
	case "Object":
		return v
	case "String":
		if v == nil {
			return nil
		}
		return String(v)
	case "boolean", "Boolean":
		return truth(v)
	}
	if v == nil {
		return nil
	}
	if s, ok := v.(string); ok && typ != "List" && typ != "Map" {
		switch short(typ) {
		case "BigDecimal":
			if d, ok := parseDec(s); ok {
				return d
			}
			fail(line, "%q is not a number", s)
		case "Integer", "int":
			return parseInt(line, s, 32)
		case "Long", "long":
			return parseInt(line, s, 64)
		case "Double", "double":
			return parseDouble(line, s)
		}
	}
	switch short(typ) {
	case "int", "Integer":
		return toInt(line, v)
	case "long", "Long":
		return toLong(line, v)
	case "double", "Double":
		toLong(line, v)
		return toFloat(v)
	case "BigDecimal":
		toLong(line, v)
		return toDec(v)
	case "List":
		if l, ok := v.(*List); ok {
			return &List{Xs: l.Xs}
		}
	case "Map":
		if _, ok := v.(*Map); ok {
			return v
		}
	}
	fail(line, "converting %s to %s is not supported", describe(v), typ)
	return nil
}

func isType(line int, typ string, v any) bool {
	ok := false
	switch short(typ) {
	case "String":
		_, ok = v.(string)
	case "Integer":
		_, ok = v.(int32)
	case "Long":
		_, ok = v.(int64)
	case "Double":
		_, ok = v.(float64)
	case "BigDecimal":
		_, ok = v.(*Dec)
	case "Number":
		ok = isNum(v)
	case "Boolean":
		_, ok = v.(bool)
	case "Map":
		_, ok = v.(*Map)
	case "List":
		l, is := v.(*List)
		ok = is && !l.Array
	default:
		fail(line, "instanceof %s is not supported", typ)
	}
	return ok
}

func construct(line int, cls string, args []any) any {
	switch cls {
	case "Random":
		argc(line, cls, args, 0, 0)
		return newRandom(line)
	case "Date":
		argc(line, cls, args, 0, 1)
		if len(args) == 1 {
			return newDate(time.UnixMilli(toLong(line, args[0])))
		}
		return newDate(time.Now())
	case "SimpleDateFormat":
		argc(line, cls, args, 1, 1)
		return newDateFormat(line, String(args[0]))
	case "XmlHolder":
		argc(line, cls, args, 1, 1)
		return NewXmlHolder(line, args[0])
	case "GroovyUtils":
		argc(line, cls, args, 1, 1)
		return &Host{Name: "GroovyUtils", Funcs: map[string]func([]any) any{
			"getXmlHolder": func(a []any) any { argc(line, "getXmlHolder", a, 1, 1); return NewXmlHolder(line, a[0]) },
		}}
	case "JsonSlurper":
		argc(line, cls, args, 0, 0)
		return &Host{Name: cls, Funcs: map[string]func([]any) any{
			"parseText": func(a []any) any { argc(line, "parseText", a, 1, 1); return parseJSON(line, String(a[0])) },
		}}
	case "StringBuilder", "StringBuffer":
		argc(line, cls, args, 0, 1)
		var sb strings.Builder
		if len(args) == 1 {
			if isNum(args[0]) {
				args = nil
			} else {
				sb.WriteString(String(args[0]))
			}
		}
		h := &Host{Name: cls, Str: sb.String}
		h.Funcs = map[string]func([]any) any{
			"append": func(a []any) any { argc(line, "append", a, 1, 1); sb.WriteString(String(a[0])); return h },
			"length": func([]any) any { return int32(jlen(sb.String())) },
		}
		return h
	case "ArrayList", "LinkedList":
		argc(line, cls, args, 0, 1)
		l := &List{Xs: []any{}}
		if len(args) == 1 {
			if o, ok := args[0].(*List); ok {
				l.Xs = append(l.Xs, o.Xs...)
			}
		}
		return l
	case "HashMap", "LinkedHashMap":
		argc(line, cls, args, 0, 1)
		m := NewMap()
		if len(args) == 1 {
			if o, ok := args[0].(*Map); ok {
				for _, k := range o.keys {
					m.Put(k, o.m[k])
				}
			}
		}
		return m
	case "Exception", "RuntimeException":
		argc(line, cls, args, 0, 1)
		if len(args) == 1 {
			return exception(args[0])
		}
		return exception(nil)
	case "String":
		argc(line, cls, args, 0, 1)
		if len(args) == 1 {
			return String(args[0])
		}
		return ""
	case "BigDecimal":
		argc(line, cls, args, 1, 1)
		return cast(line, "BigDecimal", args[0])
	}
	fail(line, "class %s is not supported", cls)
	return nil
}

func newRandom(line int) *Host {
	return &Host{Name: "Random", Funcs: map[string]func([]any) any{
		"nextInt": func(a []any) any {
			argc(line, "nextInt", a, 0, 1)
			if len(a) == 0 {
				return int32(mrand.Uint32())
			}
			n := toInt(line, a[0])
			if n <= 0 {
				fail(line, "bound must be positive")
			}
			return mrand.Int32N(n)
		},
		"nextLong":    func([]any) any { return int64(mrand.Uint64()) },
		"nextDouble":  func([]any) any { return mrand.Float64() },
		"nextBoolean": func([]any) any { return mrand.IntN(2) == 0 },
	}}
}

func newDate(t time.Time) *Host {
	return &Host{Name: "Date", Props: map[string]any{"time": t.UnixMilli()},
		Funcs: map[string]func([]any) any{
			"format": func(a []any) any { argc(0, "format", a, 1, 1); return formatDate(0, t, String(a[0])) },
		},
		Str: func() string { return formatDate(0, t, "EEE MMM dd HH:mm:ss z yyyy") }}
}

func newDateFormat(line int, p string) *Host {
	formatDate(line, time.Now(), p) // reports a bad pattern now
	return &Host{Name: "SimpleDateFormat", Funcs: map[string]func([]any) any{
		"format": func(a []any) any {
			argc(line, "format", a, 1, 1)
			switch d := a[0].(type) {
			case *Host:
				if ms, ok := d.Props["time"].(int64); ok {
					return formatDate(line, time.UnixMilli(ms), p)
				}
			case int64:
				return formatDate(line, time.UnixMilli(d), p)
			}
			fail(line, "format needs a Date but got %s", describe(a[0]))
			return nil
		},
	}}
}

func formatDate(line int, t time.Time, p string) string {
	var sb strings.Builder
	r := []rune(p)
	pad := func(v, n int) { fmt.Fprintf(&sb, "%0*d", n, v) }
	for i := 0; i < len(r); {
		c := r[i]
		if c == '\'' {
			i++
			if i < len(r) && r[i] == '\'' {
				sb.WriteRune('\'')
				i++
				continue
			}
			for {
				if i >= len(r) {
					fail(line, "the date pattern has an open quote")
				}
				if r[i] == '\'' {
					if i+1 < len(r) && r[i+1] == '\'' {
						sb.WriteRune('\'')
						i += 2
						continue
					}
					i++
					break
				}
				sb.WriteRune(r[i])
				i++
			}
			continue
		}
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			sb.WriteRune(c)
			i++
			continue
		}
		n := 1
		for i+n < len(r) && r[i+n] == c {
			n++
		}
		i += n
		switch c {
		case 'y':
			if n == 2 {
				pad(t.Year()%100, 2)
			} else {
				pad(t.Year(), n)
			}
		case 'M':
			switch {
			case n >= 4:
				sb.WriteString(t.Format("January"))
			case n == 3:
				sb.WriteString(t.Format("Jan"))
			default:
				pad(int(t.Month()), n)
			}
		case 'd':
			pad(t.Day(), n)
		case 'D':
			pad(t.YearDay(), n)
		case 'H':
			pad(t.Hour(), n)
		case 'k':
			pad((t.Hour()+23)%24+1, n)
		case 'K':
			pad(t.Hour()%12, n)
		case 'h':
			pad((t.Hour()+11)%12+1, n)
		case 'm':
			pad(t.Minute(), n)
		case 's':
			pad(t.Second(), n)
		case 'S':
			pad(t.Nanosecond()/1e6, n)
		case 'E':
			if n >= 4 {
				sb.WriteString(t.Format("Monday"))
			} else {
				sb.WriteString(t.Format("Mon"))
			}
		case 'u':
			pad((int(t.Weekday())+6)%7+1, n)
		case 'a':
			sb.WriteString(t.Format("PM"))
		case 'Z':
			sb.WriteString(t.Format("-0700"))
		case 'z':
			if n >= 4 {
				fail(line, "date pattern \"zzzz\" is not supported")
			}
			sb.WriteString(t.Format("MST"))
		case 'X':
			sb.WriteString(t.Format([]string{"Z07", "Z0700", "Z07:00"}[min(n, 3)-1]))
		default:
			fail(line, "date pattern letter %q is not supported", string(c))
		}
	}
	return sb.String()
}

func parseJSON(line int, s string) any {
	d := json.NewDecoder(bytes.NewReader([]byte(s)))
	d.UseNumber()
	var read func() any
	tok := func() json.Token {
		t, err := d.Token()
		if err != nil {
			fail(line, "the text is not valid JSON: %v", err)
		}
		return t
	}
	read = func() any {
		switch t := tok().(type) {
		case json.Delim:
			if t == '{' {
				m := NewMap()
				for d.More() {
					k := tok().(string)
					m.Put(k, read())
				}
				tok()
				return m
			}
			l := &List{Xs: []any{}}
			for d.More() {
				l.Xs = append(l.Xs, read())
			}
			tok()
			return l
		case json.Number:
			return jsonNum(line, t.String())
		default:
			return t
		}
	}
	v := read()
	if d.More() {
		fail(line, "the text has content after the JSON")
	}
	return v
}

func jsonNum(line int, s string) any {
	if strings.HasPrefix(s, "-") {
		return arith(line, "-", int32(0), number(s[1:], line))
	}
	return number(s, line)
}

// Java counts UTF-16 units.
func jlen(s string) int { return len(utf16.Encode([]rune(s))) }

func jsub(line int, s string, a, b int64) string {
	u := utf16.Encode([]rune(s))
	if b < 0 {
		b = int64(len(u))
	}
	if a < 0 || b > int64(len(u)) || a > b {
		fail(line, "begin %d, end %d, length %d", a, b, len(u))
	}
	return string(utf16.Decode(u[a:b]))
}

func (in *interp) method(line int, v any, name string, args []any) any {
	if v == nil {
		if name == "toString" && len(args) == 0 {
			return "null"
		}
		fail(line, "cannot call %s() because the value before it is null", name)
	}
	if h, ok := v.(*Host); ok {
		return hostCall(line, h, name, args)
	}
	switch name {
	case "toString":
		argc(line, name, args, 0, 0)
		return String(v)
	case "equals":
		argc(line, name, args, 1, 1)
		if isNum(v) && isNum(args[0]) && fmt.Sprintf("%T", v) != fmt.Sprintf("%T", args[0]) {
			return false
		}
		return equal(v, args[0])
	case "compareTo":
		argc(line, name, args, 1, 1)
		return int32(compare(line, v, args[0]))
	}
	switch x := v.(type) {
	case *closure:
		if name == "call" {
			return in.call(line, x, args)
		}
	case string:
		if r, ok := in.strMethod(line, x, name, args); ok {
			return r
		}
	case *List:
		if r, ok := in.listMethod(line, x, name, args); ok {
			return r
		}
	case *Map:
		if r, ok := in.mapMethod(line, x, name, args); ok {
			return r
		}
	default:
		if isNum(v) {
			if r, ok := in.numMethod(line, v, name, args); ok {
				return r
			}
		}
	}
	fail(line, "%s() is not supported on %s", name, describe(v))
	return nil
}

func hostCall(line int, h *Host, name string, args []any) any {
	if f := h.Funcs[name]; f != nil {
		return f(args)
	}
	if len(args) == 0 {
		if name == "toString" {
			return String(h)
		}
		if strings.HasPrefix(name, "get") {
			if v, ok := h.Props[lower(name[3:])]; ok {
				return v
			}
		}
	}
	if h.Open || name == "getProperty" {
		switch {
		case (name == "getProperty" || name == "get" || name == "getAt") && len(args) == 1:
			return h.Props[String(args[0])]
		case (name == "setProperty" || name == "put" || name == "putAt") && len(args) == 2:
			old := h.Props[String(args[0])]
			h.Props[String(args[0])] = args[1]
			return old
		case (name == "hasProperty" || name == "containsKey") && len(args) == 1:
			_, ok := h.Props[String(args[0])]
			return ok
		}
	}
	fail(line, "%s() is not supported on %s", name, h.Name)
	return nil
}

func (in *interp) strMethod(line int, s, name string, args []any) (any, bool) {
	str := func(i int) string {
		if args[i] == nil {
			fail(line, "%s() was given null", name)
		}
		return String(args[i])
	}
	need := func(lo, hi int) { argc(line, name, args, lo, hi) }
	switch name {
	case "size", "length":
		need(0, 0)
		return int32(jlen(s)), true
	case "isEmpty":
		return s == "", true
	case "isBlank":
		return strings.TrimSpace(s) == "", true
	case "contains":
		need(1, 1)
		return strings.Contains(s, str(0)), true
	case "startsWith":
		need(1, 1)
		return strings.HasPrefix(s, str(0)), true
	case "endsWith":
		need(1, 1)
		return strings.HasSuffix(s, str(0)), true
	case "indexOf", "lastIndexOf":
		need(1, 1)
		i := strings.Index(s, str(0))
		if name == "lastIndexOf" {
			i = strings.LastIndex(s, str(0))
		}
		if i > 0 {
			i = jlen(s[:i])
		}
		return int32(i), true
	case "substring":
		need(1, 2)
		end := int64(-1)
		if len(args) == 2 {
			if end = toLong(line, args[1]); end < 0 {
				fail(line, "end %d is negative", end)
			}
		}
		return jsub(line, s, toLong(line, args[0]), end), true
	case "trim":
		return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' }), true
	case "toUpperCase":
		need(0, 0)
		return strings.ToUpper(s), true
	case "toLowerCase":
		need(0, 0)
		return strings.ToLower(s), true
	case "capitalize":
		r := []rune(s)
		if len(r) == 0 {
			return s, true
		}
		return strings.ToUpper(string(r[0])) + string(r[1:]), true
	case "reverse":
		r := []rune(s)
		for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
			r[i], r[j] = r[j], r[i]
		}
		return string(r), true
	case "concat":
		need(1, 1)
		return s + str(0), true
	case "equalsIgnoreCase":
		need(1, 1)
		return args[0] != nil && strings.EqualFold(s, String(args[0])), true
	case "replace":
		need(2, 2)
		return strings.ReplaceAll(s, str(0), str(1)), true
	case "replaceAll", "replaceFirst":
		need(2, 2)
		if strings.Contains(str(1), `\`) {
			fail(line, "backslashes in the replacement are not supported")
		}
		re := compileRe(line, str(0))
		rep := groupRef.ReplaceAllString(str(1), "$${$1}")
		if name == "replaceAll" {
			return re.ReplaceAllString(s, rep), true
		}
		m := re.FindStringSubmatchIndex(s)
		if m == nil {
			return s, true
		}
		return s[:m[0]] + string(re.ExpandString(nil, rep, s, m)) + s[m[1]:], true
	case "matches":
		need(1, 1)
		return compileRe(line, "^(?:"+str(0)+")$").MatchString(s), true
	case "split":
		need(0, 1)
		var ps []string
		if len(args) == 0 {
			ps = strings.Fields(s)
		} else {
			ps = compileRe(line, str(0)).Split(s, -1)
			if len(ps) > 1 && ps[0] == "" && str(0) == "" {
				ps = ps[1:]
			}
			for len(ps) > 1 && ps[len(ps)-1] == "" {
				ps = ps[:len(ps)-1]
			}
		}
		return strList(ps, true), true
	case "tokenize":
		need(0, 1)
		cut := " \t\n\r\f"
		if len(args) == 1 {
			cut = str(0)
		}
		return strList(strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(cut, r) }), false), true
	case "readLines":
		return strList(strings.Split(strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n"), false), true
	case "charAt":
		need(1, 1)
		k := toLong(line, args[0])
		return jsub(line, s, k, k+1), true
	case "padLeft", "padRight":
		need(1, 2)
		p := " "
		if len(args) == 2 {
			p = str(1)
		}
		n := int(toLong(line, args[0])) - jlen(s)
		if n <= 0 || p == "" {
			return s, true
		}
		if n > 10_000_000 {
			fail(line, "padding is too large")
		}
		fill := string([]rune(strings.Repeat(p, n))[:n])
		if name == "padLeft" {
			return fill + s, true
		}
		return s + fill, true
	case "toInteger":
		return parseInt(line, strings.TrimSpace(s), 32), true
	case "toLong":
		return parseInt(line, strings.TrimSpace(s), 64), true
	case "toDouble":
		return parseDouble(line, s), true
	case "toBigDecimal":
		return cast(line, "BigDecimal", strings.TrimSpace(s)), true
	case "isInteger":
		_, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
		return err == nil, true
	case "isLong":
		_, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return err == nil, true
	case "isNumber":
		_, ok := parseDec(strings.TrimSpace(s))
		return ok, true
	case "getBytes":
		need(0, 1)
		return bytesHost([]byte(s)), true
	case "decodeBase64":
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			fail(line, "the text is not valid Base64")
		}
		return bytesHost(b), true
	case "each", "collect", "any", "every", "findAll", "find", "count":
		return nil, false
	}
	return nil, false
}

func bytesHost(b []byte) *Host {
	return &Host{Name: "bytes", Str: func() string { return string(b) }, Funcs: map[string]func([]any) any{
		"encodeBase64": func([]any) any { return base64.StdEncoding.EncodeToString(b) },
		"size":         func([]any) any { return int32(len(b)) },
	}}
}

func strList(ps []string, arr bool) *List {
	l := &List{Array: arr, Xs: make([]any, len(ps))}
	for i, p := range ps {
		l.Xs[i] = p
	}
	return l
}

func (in *interp) numMethod(line int, v any, name string, args []any) (any, bool) {
	switch name {
	case "toInteger", "intValue":
		return toInt(line, v), true
	case "toLong", "longValue":
		return toLong(line, v), true
	case "toDouble", "doubleValue":
		return toFloat(v), true
	case "toBigDecimal":
		return toDec(v), true
	case "abs":
		return staticCall(line, "Math", "abs", []any{v}), true
	case "intdiv":
		argc(line, name, args, 1, 1)
		b := toLong(line, args[0])
		if b == 0 {
			fail(line, "division by zero")
		}
		r := toLong(line, v) / b
		if _, ok := v.(int32); ok {
			return int32(r), true
		}
		return r, true
	case "times":
		argc(line, name, args, 1, 1)
		if c, ok := args[0].(*closure); ok {
			for i := int64(0); i < toLong(line, v); i++ {
				in.call(line, c, []any{int32(i)})
			}
			return nil, true
		}
	}
	return nil, false
}

func (in *interp) listMethod(line int, l *List, name string, args []any) (any, bool) {
	var f *closure
	if len(args) > 0 {
		f, _ = args[len(args)-1].(*closure)
	}
	do := func(a ...any) any { return in.call(line, f, a) }
	need := func(n int) { argc(line, name, args, n, n) }
	switch name {
	case "size":
		need(0)
		return int32(len(l.Xs)), true
	case "isEmpty":
		return len(l.Xs) == 0, true
	case "get", "getAt":
		need(1)
		return getIndex(line, l, args[0]), true
	case "contains":
		need(1)
		return caseMatch(args[0], l), true
	case "indexOf":
		need(1)
		for i, x := range l.Xs {
			if equal(x, args[0]) {
				return int32(i), true
			}
		}
		return int32(-1), true
	case "add":
		need(1)
		if l.Array {
			return nil, false
		}
		l.Xs = append(l.Xs, args[0])
		return true, true
	case "addAll":
		need(1)
		if o, ok := args[0].(*List); ok && !l.Array {
			l.Xs = append(l.Xs, o.Xs...)
			return true, true
		}
	case "first", "last":
		need(0)
		if len(l.Xs) == 0 {
			fail(line, "the list is empty")
		}
		if name == "first" {
			return l.Xs[0], true
		}
		return l.Xs[len(l.Xs)-1], true
	case "join":
		argc(line, name, args, 0, 1)
		sep := ""
		if len(args) == 1 {
			sep = String(args[0])
		}
		ss := make([]string, len(l.Xs))
		for i, x := range l.Xs {
			ss[i] = String(x)
		}
		return strings.Join(ss, sep), true
	case "reverse":
		out := &List{}
		for i := len(l.Xs) - 1; i >= 0; i-- {
			out.Xs = append(out.Xs, l.Xs[i])
		}
		return out, true
	case "unique":
		if len(args) == 0 {
			out := &List{}
			for _, x := range l.Xs {
				if !caseMatch(x, out) {
					out.Xs = append(out.Xs, x)
				}
			}
			l.Xs = out.Xs
			return l, true
		}
	case "sum":
		if len(args) == 0 {
			var r any
			for i, x := range l.Xs {
				if i == 0 {
					r = x
				} else {
					r = in.binOp(line, "+", r, x)
				}
			}
			return r, true
		}
	case "max", "min":
		if len(args) == 0 {
			var r any
			for i, x := range l.Xs {
				if i == 0 || (compare(line, x, r) > 0) == (name == "max") && compare(line, x, r) != 0 {
					r = x
				}
			}
			return r, true
		}
	case "sort":
		if len(args) == 0 {
			sort.SliceStable(l.Xs, func(i, j int) bool { return compare(line, l.Xs[i], l.Xs[j]) < 0 })
			return l, true
		}
		if len(args) == 1 && f != nil && len(f.c.params) < 2 {
			sort.SliceStable(l.Xs, func(i, j int) bool { return compare(line, do(l.Xs[i]), do(l.Xs[j])) < 0 })
			return l, true
		}
	}
	if f == nil || len(args) != 1 {
		return nil, false
	}
	xs := append([]any(nil), l.Xs...)
	switch name {
	case "each":
		for _, x := range xs {
			do(x)
		}
		return l, true
	case "eachWithIndex":
		for i, x := range xs {
			do(x, int32(i))
		}
		return l, true
	case "collect":
		out := &List{Xs: []any{}}
		for _, x := range xs {
			out.Xs = append(out.Xs, do(x))
		}
		return out, true
	case "find":
		for _, x := range xs {
			if truth(do(x)) {
				return x, true
			}
		}
		return nil, true
	case "findAll":
		out := &List{Xs: []any{}}
		for _, x := range xs {
			if truth(do(x)) {
				out.Xs = append(out.Xs, x)
			}
		}
		return out, true
	case "any":
		for _, x := range xs {
			if truth(do(x)) {
				return true, true
			}
		}
		return false, true
	case "every":
		for _, x := range xs {
			if !truth(do(x)) {
				return false, true
			}
		}
		return true, true
	}
	return nil, false
}

func (in *interp) mapMethod(line int, m *Map, name string, args []any) (any, bool) {
	need := func(n int) { argc(line, name, args, n, n) }
	switch name {
	case "size":
		return int32(len(m.keys)), true
	case "isEmpty":
		return len(m.keys) == 0, true
	case "get", "getAt":
		argc(line, name, args, 1, 2)
		v, ok := m.Get(mapKey(line, args[0]))
		if !ok && len(args) == 2 {
			m.Put(mapKey(line, args[0]), args[1])
			return args[1], true
		}
		return v, true
	case "put", "putAt":
		need(2)
		old, _ := m.Get(mapKey(line, args[0]))
		m.Put(mapKey(line, args[0]), args[1])
		return old, true
	case "remove":
		need(1)
		return m.remove(mapKey(line, args[0])), true
	case "containsKey":
		need(1)
		_, ok := m.Get(mapKey(line, args[0]))
		return ok, true
	case "keySet":
		return &List{Xs: append([]any{}, m.keys...)}, true
	case "values":
		out := &List{Xs: []any{}}
		for _, k := range m.keys {
			out.Xs = append(out.Xs, m.m[k])
		}
		return out, true
	case "each", "any", "every", "collect", "find":
		need(1)
		if f, ok := args[0].(*closure); ok {
			var out []any
			for _, k := range append([]any(nil), m.keys...) {
				var r any
				if len(f.c.params) == 2 {
					r = in.call(line, f, []any{k, m.m[k]})
				} else {
					r = in.call(line, f, []any{entry(k, m.m[k])})
				}
				switch {
				case name == "any" && truth(r):
					return true, true
				case name == "every" && !truth(r):
					return false, true
				case name == "find" && truth(r):
					return entry(k, m.m[k]), true
				}
				out = append(out, r)
			}
			switch name {
			case "any":
				return false, true
			case "every":
				return true, true
			case "find":
				return nil, true
			case "collect":
				return &List{Xs: out}, true
			}
			return m, true
		}
	}
	return nil, false
}
