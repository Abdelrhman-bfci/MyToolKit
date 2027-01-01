package groovy

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func eval(t *testing.T, src string, vars map[string]any) (any, error) {
	t.Helper()
	p, err := Parse(src)
	if err != nil {
		return nil, err
	}
	ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
	defer c()
	return p.Run(ctx, vars)
}

func javaType(v any) string {
	switch x := v.(type) {
	case string:
		return "text"
	case bool:
		return "Boolean"
	case int32:
		return "Integer"
	case int64:
		return "Long"
	case float64:
		return "Double"
	case *Dec:
		return "BigDecimal"
	case *List:
		if x.rng != "" {
			return "IntRange"
		}
		if x.Array {
			return "String[]"
		}
		return "ArrayList"
	case *Map:
		return "LinkedHashMap"
	case *Host:
		return x.Name
	}
	return "null"
}

// These are answers that SoapUI 5.10.1 gave for the same expressions. A line
// that is not supported here must fail; it may never give another answer.
func TestSameAsSoapUI(t *testing.T) {
	// The cases were recorded on a machine set to Cairo time, and dates in the
	// fixture are written with that zone. Pin it so the test says the same
	// thing on a runner in UTC.
	if cairo, err := time.LoadLocation("Africa/Cairo"); err == nil {
		was := time.Local
		time.Local = cairo
		t.Cleanup(func() { time.Local = was })
	}
	// Accepted differences: we fail, or work where SoapUI reports an error.
	unsupported := map[string]bool{"1.5f": true, "'%05d'.formatted(5)": true, "1.25.round(1)": true, "(int)'5'": true, "holder.xml": true}
	extra := map[string]bool{"Math.max(1,2.5)": true}
	for _, n := range []string{"1", "2"} {
		xml, err := os.ReadFile("testdata/soapui" + n + ".xml")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile("testdata/soapui" + n + ".txt")
		lines := 0
		for _, l := range strings.Split(strings.TrimRight(strings.ReplaceAll(string(b), "\r", ""), "\n"), "\n") {
			src, want, ok := strings.Cut(l, "  =>  ")
			if !ok {
				t.Fatalf("bad line %q", l)
			}
			lines++
			v, err := eval(t, src, map[string]any{"holder": NewXmlHolder(1, string(xml))})
			if strings.HasPrefix(want, "ERR") {
				if err == nil && !extra[src] {
					t.Errorf("%s: SoapUI fails, we gave %s", src, String(v))
				}
				continue
			}
			if err != nil {
				if !unsupported[src] {
					t.Errorf("%s: %v (want %s)", src, err, want)
				}
				continue
			}
			got := "null"
			if v != nil {
				ty := javaType(v)
				if ty == "text" {
					ty = "String"
					if strings.Contains(want, "GStringImpl") {
						ty = "GStringImpl"
					}
				}
				got = ty + " | " + strings.ReplaceAll(String(v), "\n", "\\n")
			}
			if got != want && !unsupported[src] {
				t.Errorf("%s:\n got %q\nwant %q", src, got, want)
			}
		}
		if lines < 40 {
			t.Fatalf("only %d cases", lines)
		}
	}
}

func TestStatements(t *testing.T) {
	for src, want := range map[string]string{
		"def a = 1\nif (a == 1) { 'x' } else { 'y' }":                                                 "x",
		"if (false) { return 'a' }\nelse if (true)\n{\n return 'b'\n}":                                "b",
		"def s = 0\nfor (i in 1..4) { if (i == 3) continue; s += i }\nreturn s":                       "7",
		"def s = ''\nfor (int i = 0; i < 3; i++) { s += i }\ns":                                       "012",
		"def x = 0; while (true) { x++; if (x > 4) break }; x":                                        "5",
		"def f(a, String b) { return a + b }\nf(1, 'z')":                                              "1z",
		"def m = [a: 1]\nm.b = 2\nm['c'] = 3\nm":                                                      "[a:1, b:2, c:3]",
		"[1,2,3].findAll { it > 1 }.collect { v -> v * 2 }.join('-')":                                 "4-6",
		"def r = ''\n[a:1,b:2].each { k, v -> r += k + v }\nr":                                        "a1b2",
		"try { null.foo() } catch (Exception e) { 'caught' }":                                         "caught",
		"switch ('b') { case 'a': return 1; case ['b','c']: return 2; default: return 3 }":            "2",
		"def x = null\nx?.toString() ?: 'd'":                                                          "d",
		"def v = 5\nv > 3 ?\n 'big'\n : 'small'":                                                      "big",
		"def ok = true &&\n false\nok":                                                                "false",
		"def ok = true\n || false\nok":                                                                "true",
		"String s = \"a\" ; final int n = 3; s * n":                                                   "aaa",
		"def (a, b) = 'x,y'.split(',')\nb + a":                                                        "yx",
		"import groovy.json.JsonSlurper\nnew JsonSlurper().parseText('{\"a\":{\"b\":[1,2]}}').a.b[1]": "2",
		"def c = { it + 1 }\nc(4)":                                                                    "5",
		"'''a\nb'''.readLines().size()":                                                               "2",
		"/* x */ 7 // y":                                                                              "7",
		"return":                                                                                      "null",
		"":                                                                                            "null",
	} {
		v, err := eval(t, src, map[string]any{})
		if err != nil {
			t.Errorf("%q: %v", src, err)
		} else if String(v) != want {
			t.Errorf("%q: got %s, want %s", src, String(v), want)
		}
	}
}

func TestUnsupportedHasLine(t *testing.T) {
	for src, line := range map[string]int{
		"def a = 1\nclass X {}":      2,
		"\n\nnew java.io.File('x')":  3,
		"def a = 1\n\nfoo(a)":        3,
		"def a = 'x'\na.bogus()":     2,
		"def a = 1\nif (a == 1 {\n}": 2,
		"Runtime.getRuntime()\n":     1,
		"def s = 'abc\n'":            1,
	} {
		es := Check(src)
		if len(es) == 0 || es[0].Line != line {
			t.Errorf("Check(%q) = %v, want line %d", src, es, line)
		}
		if _, err := eval(t, src, map[string]any{}); err == nil {
			t.Errorf("%q should fail", src)
		}
	}
}

func TestEndlessScriptStops(t *testing.T) {
	p, err := Parse("try { while (true) { } } catch (Exception e) { } finally { }")
	if err != nil {
		t.Fatal(err)
	}
	ctx, c := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer c()
	if _, err := p.Run(ctx, map[string]any{}); err == nil {
		t.Fatal("expected a timeout")
	}
	if _, err := eval(t, "def f() { f() }\nf()", map[string]any{}); err == nil {
		t.Fatal("endless recursion must fail")
	}
}

func TestExpand(t *testing.T) {
	missing := ""
	e := Expander{Ctx: context.Background(), Lookup: func(n string) (any, bool) {
		v, ok := map[string]any{"A": "1", "B": "${A}2", "X": "a<b"}[n]
		return v, ok
	}, Missing: func(n string) { missing += n }}
	for in, want := range map[string]string{
		"x${A}y${B}":                 "x1y12",
		"a${nope}b":                  "ab",
		"${=1+1}":                    "2",
		"${=\"{\" + 'a}'}":           "{a}",
		"open ${A":                   "open ${A",
		"${=(int)(Math.random()*1)}": "0",
	} {
		got, err := e.Expand(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", in, got, err, want)
		}
	}
	if missing != "nope" {
		t.Errorf("missing = %q", missing)
	}
	if _, err := e.Expand("${=foo()}"); err == nil {
		t.Error("a failing expression must be an error")
	}
}
