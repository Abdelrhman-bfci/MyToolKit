package groovy

import (
	"regexp"

	"mytoolkit/internal/xmlx"
)

var groupRef = regexp.MustCompile(`\$(\d)`)

// NewXmlHolder is SoapUI's XmlHolder: holder["//xpath"] reads values.
func NewXmlHolder(line int, src any) *Host {
	if src == nil {
		fail(line, "XmlHolder was given null")
	}
	doc, err := xmlx.Parse(String(src))
	if err != nil {
		fail(line, "the request is not valid XML: %v", err)
	}
	extra := map[string]string{}
	vals := func(k any) []*string {
		vs, err := doc.Values(String(k), extra)
		if err != nil {
			fail(line, "%v", err)
		}
		return vs
	}
	one := func(k any) any {
		if vs := vals(k); len(vs) > 0 {
			return ptr(vs[0])
		}
		return nil
	}
	h := &Host{Name: "XmlHolder"}
	h.Index = func(k any) any {
		if s := String(k); s == "xml" {
			return String(src)
		}
		vs := vals(k)
		if len(vs) == 1 {
			return ptr(vs[0])
		}
		return ptrList(vs)
	}
	h.Funcs = map[string]func([]any) any{
		"get":           func(a []any) any { argc(line, "get", a, 1, 1); return h.Index(a[0]) },
		"getNodeValue":  func(a []any) any { argc(line, "getNodeValue", a, 1, 1); return one(a[0]) },
		"getNodeValues": func(a []any) any { argc(line, "getNodeValues", a, 1, 1); return ptrList(vals(a[0])) },
		"getXml":        func(a []any) any { return String(src) },
		"declareNamespace": func(a []any) any {
			argc(line, "declareNamespace", a, 2, 2)
			extra[String(a[0])] = String(a[1])
			return nil
		},
	}
	return h
}

func ptr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func ptrList(vs []*string) *List {
	l := &List{Array: true, Xs: make([]any, len(vs))}
	for i, v := range vs {
		l.Xs[i] = ptr(v)
	}
	return l
}
