// Package xmlx reads XML and answers XPath the way SoapUI does: a name without
// a prefix only matches elements that have no namespace.
package xmlx

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/antchfx/xmlquery"
	"github.com/antchfx/xpath"
)

type Doc struct {
	Root *xmlquery.Node
	ns   map[string]string
}

const defaultNS = "_default_"

func Parse(s string) (*Doc, error) {
	root, err := xmlquery.Parse(strings.NewReader(strings.TrimPrefix(s, "\ufeff")))
	if err != nil {
		return nil, err
	}
	d := &Doc{Root: root, ns: map[string]string{}}
	var walk func(n *xmlquery.Node)
	walk = func(n *xmlquery.Node) {
		if n.Type == xmlquery.ElementNode {
			for _, a := range n.Attr {
				if a.Name.Space == "xmlns" {
					if _, ok := d.ns[a.Name.Local]; !ok {
						d.ns[a.Name.Local] = a.Value
					}
				}
			}
			// The library matches //a to <a xmlns="x">, which SoapUI does not.
			if n.Prefix == "" && n.NamespaceURI != "" {
				n.Prefix = defaultNS
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return d, nil
}

// FirstBodyElement returns the first element in the SOAP body, or nil.
func (d *Doc) FirstBodyElement() *xmlquery.Node {
	env := firstElement(d.Root)
	if env == nil || env.Data != "Envelope" {
		return nil
	}
	for b := env.FirstChild; b != nil; b = b.NextSibling {
		if b.Type == xmlquery.ElementNode && b.Data == "Body" {
			return firstElement(b)
		}
	}
	return nil
}

func firstElement(n *xmlquery.Node) *xmlquery.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xmlquery.ElementNode {
			return c
		}
	}
	return nil
}

// QName is {namespace}local.
func QName(n *xmlquery.Node) string { return "{" + n.NamespaceURI + "}" + n.Data }

// Values evaluates an XPath. Numbers and booleans come back as one text. As in
// SoapUI, the value of an element is its first child when that is text, and nil
// otherwise (an empty element, or one that starts with a child element).
func (d *Doc) Values(expr string, extra map[string]string) ([]*string, error) {
	// SoapUI scripts may start with: declare namespace ns='uri';
	ns := map[string]string{}
	for k, v := range d.ns {
		ns[k] = v
	}
	for k, v := range extra {
		ns[k] = v
	}
	rest := strings.TrimSpace(expr)
	for strings.HasPrefix(rest, "declare namespace") {
		decl, tail, ok := strings.Cut(rest[len("declare namespace"):], ";")
		if !ok {
			// Without a ";" the declaration ends at its closing quote.
			q := strings.IndexAny(decl, `'"`)
			if q < 0 {
				return nil, fmt.Errorf("invalid namespace declaration in XPath")
			}
			e := strings.IndexByte(decl[q+1:], decl[q])
			if e < 0 {
				return nil, fmt.Errorf("invalid namespace declaration in XPath")
			}
			decl, tail = decl[:q+e+2], decl[q+e+2:]
		}
		p, u, ok := strings.Cut(decl, "=")
		if !ok {
			return nil, fmt.Errorf("invalid namespace declaration in XPath")
		}
		ns[strings.TrimSpace(p)] = strings.Trim(strings.TrimSpace(u), `'"`)
		rest = strings.TrimSpace(tail)
	}
	x, err := compile(rest, ns)
	if err != nil {
		return nil, err
	}
	switch v := x.Evaluate(xmlquery.CreateXPathNavigator(d.Root)).(type) {
	case *xpath.NodeIterator:
		out := []*string{}
		for v.MoveNext() {
			nav := v.Current()
			if nav.NodeType() == xpath.ElementNode {
				out = append(out, firstText(nav.(*xmlquery.NodeNavigator).Current()))
				continue
			}
			s := nav.Value()
			out = append(out, &s)
		}
		return out, nil
	case float64:
		return one(strconv.FormatFloat(v, 'f', -1, 64)), nil
	case bool:
		return one(strconv.FormatBool(v)), nil
	case string:
		return one(v), nil
	}
	return nil, fmt.Errorf("XPath gave an unknown result")
}

func compile(expr string, ns map[string]string) (x *xpath.Expr, err error) {
	defer func() { // the library panics on some invalid input
		if r := recover(); r != nil {
			err = fmt.Errorf("invalid XPath %q: %v", expr, r)
		}
	}()
	x, err = xpath.CompileWithNS(expr, ns)
	if err != nil {
		return nil, fmt.Errorf("invalid XPath %q: %w", expr, err)
	}
	return x, nil
}

func one(s string) []*string { return []*string{&s} }

func firstText(n *xmlquery.Node) *string {
	c := n.FirstChild
	if c == nil || c.Type != xmlquery.TextNode && c.Type != xmlquery.CharDataNode {
		return nil
	}
	s := ""
	for ; c != nil && (c.Type == xmlquery.TextNode || c.Type == xmlquery.CharDataNode); c = c.NextSibling {
		s += c.Data
	}
	return &s
}
