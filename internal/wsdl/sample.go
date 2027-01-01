package wsdl

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/antchfx/xmlquery"
)

const maxSample = 400_000

type gen struct {
	d      *Def
	sb     strings.Builder
	prefix map[string]string
	order  []string
	stack  []*xmlquery.Node
}

// Sample builds a message with "?" values for the operation.
func (d *Def) Sample(op Operation, soapVersion string, output bool) string {
	g := &gen{d: d, prefix: map[string]string{}}
	ps, root := op.in, op.Input
	if output {
		ps, root = op.out, op.Output
	}
	if op.RPC {
		tag := g.tag(root)
		g.line(2, "<"+tag+">")
		for _, p := range ps {
			if p.element.Local != "" {
				g.element(d.elements[p.element], p.element, 3)
			} else {
				g.content("<"+p.name, p.name, p.typ, nil, 3)
			}
		}
		g.line(2, "</"+tag+">")
	} else {
		for _, p := range ps {
			g.element(d.elements[p.element], p.element, 2)
		}
	}
	env := Env11
	if soapVersion == "1.2" {
		env = Env12
	}
	var h strings.Builder
	h.WriteString(`<soapenv:Envelope xmlns:soapenv="` + env + `"`)
	for _, ns := range g.order {
		fmt.Fprintf(&h, ` xmlns:%s="%s"`, g.prefix[ns], html.EscapeString(ns))
	}
	return h.String() + ">\n   <soapenv:Header/>\n   <soapenv:Body>\n" + g.sb.String() + "   </soapenv:Body>\n</soapenv:Envelope>"
}

var word = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*`)

func (g *gen) tag(q QN) string {
	if q.NS == "" {
		return q.Local
	}
	p, ok := g.prefix[q.NS]
	if !ok {
		base := "ns"
		for _, w := range word.FindAllString(q.NS, -1) {
			if w == "http" || w == "https" || w == "urn" || w == "www" || w == "com" {
				continue
			}
			base = strings.ToLower(w)
			break
		}
		if len(base) > 4 {
			base = base[:3]
		}
		if base == "xml" || base == "soap" {
			base = "ns"
		}
		p = base
		for i := 1; g.taken(p); i++ {
			p = fmt.Sprintf("%s%d", base, i)
		}
		g.prefix[q.NS] = p
		g.order = append(g.order, q.NS)
	}
	return p + ":" + q.Local
}

func (g *gen) taken(p string) bool {
	for _, x := range g.prefix {
		if x == p {
			return true
		}
	}
	return false
}

func (g *gen) line(in int, s string) { g.sb.WriteString(strings.Repeat("   ", in) + s + "\n") }

func (g *gen) element(n *xmlquery.Node, q QN, in int) {
	if n == nil {
		g.line(in, "<"+g.tag(q)+">?</"+g.tag(q)+">")
		return
	}
	tag := g.tag(q)
	typ := QN{}
	if t := attr(n, "type"); t != "" {
		typ = qname(n, t)
	}
	g.content("<"+tag, tag, typ, n, in)
}

// content writes the element with the given type, or the type inside n.
func (g *gen) content(open, tag string, typ QN, n *xmlquery.Node, in int) {
	var def *xmlquery.Node
	if typ.Local != "" {
		def = g.d.types[typ]
	} else if n != nil {
		if k := kids(n, nsXSD, "complexType", "simpleType"); len(k) > 0 {
			def = k[0]
		}
	}
	if def == nil || def.Data == "simpleType" {
		v := "?"
		if n != nil {
			if f := attr(n, "fixed"); f != "" {
				v = html.EscapeString(f)
			} else if f := attr(n, "default"); f != "" {
				v = html.EscapeString(f)
			}
		}
		if v == "?" {
			v = g.enum(def)
		}
		g.line(in, open+">"+v+"</"+tag+">")
		return
	}
	for _, s := range g.stack {
		if s == def {
			g.line(in, "<!--"+tag+" repeats here-->")
			return
		}
	}
	if len(g.stack) > 40 || g.sb.Len() > maxSample {
		g.line(in, "<!--sample shortened-->")
		return
	}
	g.stack = append(g.stack, def)
	defer func() { g.stack = g.stack[:len(g.stack)-1] }()
	attrs := g.attrs(def)
	mark := g.sb.Len()
	g.line(in, open+attrs+">")
	body := g.sb.Len()
	simple := g.children(def, in+1)
	if g.sb.Len() == body {
		s := g.sb.String()[:mark]
		g.sb.Reset()
		g.sb.WriteString(s)
		if simple {
			g.line(in, open+attrs+">?</"+tag+">")
		} else {
			g.line(in, open+attrs+"/>")
		}
		return
	}
	g.line(in, "</"+tag+">")
}

func (g *gen) enum(def *xmlquery.Node) string {
	if def != nil {
		for _, r := range kids(def, nsXSD, "restriction") {
			if e := kids(r, nsXSD, "enumeration"); len(e) > 0 {
				return html.EscapeString(attr(e[0], "value"))
			}
		}
	}
	return "?"
}

func (g *gen) attrs(def *xmlquery.Node) string {
	var sb strings.Builder
	var walk func(n *xmlquery.Node, depth int)
	walk = func(n *xmlquery.Node, depth int) {
		if n == nil || depth > 20 {
			return
		}
		for _, c := range kids(n, nsXSD) {
			switch c.Data {
			case "attribute":
				name := attr(c, "name")
				if r := attr(c, "ref"); r != "" {
					name = g.tag(qname(c, r))
				}
				if attr(c, "use") != "prohibited" && name != "" && !strings.HasPrefix(name, "xml:") {
					v := attr(c, "fixed")
					if v == "" {
						v = "?"
					}
					fmt.Fprintf(&sb, ` %s="%s"`, name, html.EscapeString(v))
				}
			case "attributeGroup":
				walk(g.d.attrGroups[qname(c, attr(c, "ref"))], depth+1)
			case "complexContent", "simpleContent":
				walk(c, depth+1)
			case "extension":
				if t := g.d.types[qname(c, attr(c, "base"))]; t != nil && t.Data == "complexType" {
					walk(t, depth+1)
				}
				walk(c, depth+1)
			case "restriction":
				walk(c, depth+1)
			}
		}
	}
	walk(def, 0)
	return sb.String()
}

// children writes the child elements. It reports true for text content.
func (g *gen) children(n *xmlquery.Node, in int) bool {
	simple := false
	for _, c := range kids(n, nsXSD) {
		if g.sb.Len() > maxSample {
			return simple
		}
		switch c.Data {
		case "sequence", "all":
			g.children(c, in)
		case "choice":
			g.line(in, "<!--choose one of the following-->")
			g.children(c, in)
		case "group":
			if r := g.d.groups[qname(c, attr(c, "ref"))]; r != nil && len(g.stack) < 40 {
				g.stack = append(g.stack, r)
				g.children(r, in)
				g.stack = g.stack[:len(g.stack)-1]
			}
		case "any":
			g.line(in, "<!--any elements are allowed here-->")
		case "simpleContent":
			simple = true
		case "complexContent":
			g.children(c, in)
		case "restriction":
			g.children(c, in)
		case "extension":
			if t := g.d.types[qname(c, attr(c, "base"))]; t != nil && len(g.stack) < 40 {
				g.stack = append(g.stack, t)
				g.children(t, in)
				g.stack = g.stack[:len(g.stack)-1]
			}
			g.children(c, in)
		case "element":
			if attr(c, "maxOccurs") == "0" {
				continue
			}
			var note []string
			if attr(c, "minOccurs") == "0" {
				note = append(note, "optional")
			}
			if m := attr(c, "maxOccurs"); m != "" && m != "1" {
				note = append(note, "can repeat")
			}
			if note != nil {
				g.line(in, "<!--"+strings.Join(note, ", ")+"-->")
			}
			if r := attr(c, "ref"); r != "" {
				q := qname(c, r)
				g.element(g.d.elements[q], q, in)
				continue
			}
			q := QN{"", attr(c, "name")}
			form := attr(c, "form")
			if sc := schemaOf(c); form == "" && sc != nil {
				form = attr(sc, "elementFormDefault")
			}
			if form == "qualified" {
				q.NS = tns(c)
			}
			g.element(c, q, in)
		}
	}
	return simple
}
