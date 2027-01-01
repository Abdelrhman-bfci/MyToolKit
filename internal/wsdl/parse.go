package wsdl

import (
	"fmt"
	"sort"
	"strings"

	"github.com/antchfx/xmlquery"
)

const (
	nsWSDL   = "http://schemas.xmlsoap.org/wsdl/"
	nsSoap11 = "http://schemas.xmlsoap.org/wsdl/soap/"
	nsSoap12 = "http://schemas.xmlsoap.org/wsdl/soap12/"
	nsXSD    = "http://www.w3.org/2001/XMLSchema"
	Env11    = "http://schemas.xmlsoap.org/soap/envelope/"
	Env12    = "http://www.w3.org/2003/05/soap-envelope"
)

type QN struct{ NS, Local string }

func (q QN) String() string { return "{" + q.NS + "}" + q.Local }

type part struct {
	name    string
	element QN
	typ     QN
}

type Operation struct {
	Name, Action  string
	Input, Output QN // first body element
	RPC           bool
	bodyNS        string
	in, out       []part
}

type Binding struct {
	Name        QN
	SoapVersion string
	Operations  []Operation
}

type Def struct {
	Bindings  []Binding
	Endpoints map[string][]string // by binding local name

	elements, types, groups, attrGroups, attributes map[QN]*xmlquery.Node
}

func kids(n *xmlquery.Node, ns string, names ...string) []*xmlquery.Node {
	var out []*xmlquery.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xmlquery.ElementNode || c.NamespaceURI != ns {
			continue
		}
		if len(names) == 0 {
			out = append(out, c)
		}
		for _, w := range names {
			if c.Data == w {
				out = append(out, c)
			}
		}
	}
	return out
}

func attr(n *xmlquery.Node, name string) string {
	for _, a := range n.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// qname resolves "p:name" with the namespaces in scope at n.
func qname(n *xmlquery.Node, v string) QN {
	if v == "" {
		return QN{}
	}
	p, l, ok := strings.Cut(strings.TrimSpace(v), ":")
	if !ok {
		p, l = "", p
	}
	for x := n; x != nil; x = x.Parent {
		for _, a := range x.Attr {
			if (p == "" && a.Name.Space == "" && a.Name.Local == "xmlns") || (p != "" && a.Name.Space == "xmlns" && a.Name.Local == p) {
				return QN{a.Value, l}
			}
		}
	}
	return QN{"", l}
}

func schemaOf(n *xmlquery.Node) *xmlquery.Node {
	for x := n; x != nil; x = x.Parent {
		if x.Data == "schema" && x.NamespaceURI == nsXSD {
			return x
		}
	}
	return nil
}

func tns(n *xmlquery.Node) string {
	if s := schemaOf(n); s != nil {
		return attr(s, "targetNamespace")
	}
	return ""
}

// Parse reads the operations and the schemas.
func (s *Set) Parse() (*Def, error) {
	d := &Def{Endpoints: map[string][]string{}, elements: map[QN]*xmlquery.Node{}, types: map[QN]*xmlquery.Node{}, groups: map[QN]*xmlquery.Node{}, attrGroups: map[QN]*xmlquery.Node{}, attributes: map[QN]*xmlquery.Node{}}
	names := make([]string, 0, len(s.Files))
	for n := range s.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	msgs, ports := map[QN]*xmlquery.Node{}, map[QN]*xmlquery.Node{}
	var binds, services []*xmlquery.Node
	for _, n := range names {
		doc, err := xmlquery.Parse(strings.NewReader(strings.TrimPrefix(s.Files[n], "\ufeff")))
		if err != nil {
			return nil, fmt.Errorf("%s is not valid XML: %w", n, err)
		}
		for _, defs := range kids(doc, nsWSDL, "definitions") {
			t := attr(defs, "targetNamespace")
			for _, m := range kids(defs, nsWSDL, "message") {
				msgs[QN{t, attr(m, "name")}] = m
			}
			for _, m := range kids(defs, nsWSDL, "portType") {
				ports[QN{t, attr(m, "name")}] = m
			}
			binds = append(binds, kids(defs, nsWSDL, "binding")...)
			services = append(services, kids(defs, nsWSDL, "service")...)
			for _, ty := range kids(defs, nsWSDL, "types") {
				for _, sc := range kids(ty, nsXSD, "schema") {
					d.schema(sc, attr(sc, "targetNamespace"))
				}
			}
		}
		for _, sc := range kids(doc, nsXSD, "schema") {
			d.schema(sc, attr(sc, "targetNamespace"))
		}
	}
	d.chameleons(s, names)
	for _, b := range binds {
		if x, ok := d.binding(b, msgs, ports); ok {
			d.Bindings = append(d.Bindings, x)
		}
	}
	for _, sv := range services {
		for _, p := range kids(sv, nsWSDL, "port") {
			for _, ns := range []string{nsSoap11, nsSoap12} {
				for _, a := range kids(p, ns, "address") {
					b := qname(p, attr(p, "binding")).Local
					d.Endpoints[b] = append(d.Endpoints[b], attr(a, "location"))
				}
			}
		}
	}
	return d, nil
}

func (d *Def) schema(sc *xmlquery.Node, t string) {
	for _, c := range kids(sc, nsXSD) {
		q := QN{t, attr(c, "name")}
		var m map[QN]*xmlquery.Node
		switch c.Data {
		case "element":
			m = d.elements
		case "complexType", "simpleType":
			m = d.types
		case "group":
			m = d.groups
		case "attributeGroup":
			m = d.attrGroups
		case "attribute":
			m = d.attributes
		default:
			continue
		}
		if _, ok := m[q]; !ok {
			m[q] = c
		}
	}
}

// chameleons handles xsd:include of a schema without a target namespace: its
// content belongs to the namespace of the schema that includes it.
func (d *Def) chameleons(s *Set, names []string) {
	for _, n := range names {
		doc, err := xmlquery.Parse(strings.NewReader(strings.TrimPrefix(s.Files[n], "\ufeff")))
		if err != nil {
			continue
		}
		for _, inc := range xmlquery.Find(doc, "//*[local-name()='include']") {
			t := tns(inc)
			f, ok := s.Files[attr(inc, "schemaLocation")]
			if t == "" || !ok {
				continue
			}
			sub, err := xmlquery.Parse(strings.NewReader(strings.TrimPrefix(f, "\ufeff")))
			if err != nil {
				continue
			}
			for _, sc := range kids(sub, nsXSD, "schema") {
				if attr(sc, "targetNamespace") == "" {
					hasDefault := false
					for _, a := range sc.Attr {
						hasDefault = hasDefault || a.Name.Space == "" && a.Name.Local == "xmlns"
					}
					xmlquery.AddAttr(sc, "targetNamespace", t)
					if !hasDefault {
						xmlquery.AddAttr(sc, "xmlns", t)
					}
					d.schema(sc, t)
				}
			}
		}
	}
}

func (d *Def) binding(b *xmlquery.Node, msgs, ports map[QN]*xmlquery.Node) (Binding, bool) {
	ns, ver := nsSoap11, "1.1"
	sb := kids(b, nsSoap11, "binding")
	if len(sb) == 0 {
		ns, ver = nsSoap12, "1.2"
		if sb = kids(b, nsSoap12, "binding"); len(sb) == 0 {
			return Binding{}, false
		}
	}
	root := b.Parent
	out := Binding{Name: QN{attr(root, "targetNamespace"), attr(b, "name")}, SoapVersion: ver}
	pt := ports[qname(b, attr(b, "type"))]
	for _, o := range kids(b, nsWSDL, "operation") {
		op := Operation{Name: attr(o, "name"), RPC: attr(sb[0], "style") == "rpc"}
		for _, so := range kids(o, ns, "operation") {
			op.Action = attr(so, "soapAction")
			if st := attr(so, "style"); st != "" {
				op.RPC = st == "rpc"
			}
		}
		only := map[string]string{}
		for _, io := range kids(o, nsWSDL, "input", "output") {
			for _, body := range kids(io, ns, "body") {
				only[io.Data] = attr(body, "parts")
				if io.Data == "input" {
					op.bodyNS = attr(body, "namespace")
				}
			}
		}
		if pt != nil {
			for _, po := range kids(pt, nsWSDL, "operation") {
				if attr(po, "name") != op.Name {
					continue
				}
				for _, io := range kids(po, nsWSDL, "input", "output") {
					ps := parts(msgs[qname(io, attr(io, "message"))], only[io.Data])
					q := QN{op.bodyNS, op.Name}
					if io.Data == "output" {
						q.Local += "Response"
					}
					if !op.RPC {
						q = QN{}
						if len(ps) > 0 {
							q = ps[0].element
						}
					}
					if io.Data == "input" {
						op.in, op.Input = ps, q
					} else {
						op.out, op.Output = ps, q
					}
				}
				break
			}
		}
		out.Operations = append(out.Operations, op)
	}
	return out, true
}

func parts(m *xmlquery.Node, only string) []part {
	if m == nil {
		return nil
	}
	var out []part
	for _, p := range kids(m, nsWSDL, "part") {
		n := attr(p, "name")
		if only != "" && !contains(strings.Fields(only), n) {
			continue
		}
		out = append(out, part{n, qname(p, attr(p, "element")), qname(p, attr(p, "type"))})
	}
	return out
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
