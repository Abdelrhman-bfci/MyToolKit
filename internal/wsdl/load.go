// Package wsdl loads a WSDL with everything it imports, lists its SOAP
// operations and builds sample messages.
package wsdl

import (
	"context"
	"crypto/tls"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Set is a WSDL and its imports, stored under plain file names.
type Set struct {
	Files map[string]string
	Root  string
}

const maxParts = 500

var importRef = regexp.MustCompile(`(<(?:[\w.-]+:)?(?:import|include|redefine)\b[^>]*?\b(?:schemaLocation|location)\s*=\s*)("[^"]*"|'[^']*')`)
var comments = regexp.MustCompile(`(?s)<!--.*?-->`)
var wideFile = regexp.MustCompile(`[^\w.-]+`)

// normal turns "file:\D:\a b\x.wsdl", "D:\x.wsdl" and URLs into one form.
func normal(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		s = strings.ReplaceAll(s, `\`, "/")
		s = strings.TrimPrefix(s, "file:")
		s = strings.TrimLeft(s, "/")
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
		return "file:///" + s
	}
	return s
}

func resolve(base, ref string) string {
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "file:") || regexp.MustCompile(`^[A-Za-z]:[\\/]`).MatchString(ref) {
		return normal(ref)
	}
	if strings.HasPrefix(base, "file:///") {
		return "file:///" + path.Join(path.Dir(base[8:]), strings.ReplaceAll(ref, `\`, "/"))
	}
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

func localName(loc string, used map[string]string) string {
	name, ext := "", ".xsd"
	if u, err := url.Parse(loc); err == nil && strings.HasPrefix(loc, "http") {
		name = path.Base(u.Path)
		if u.RawQuery != "" {
			name += "_" + u.RawQuery
		}
	} else {
		name = path.Base(loc)
	}
	name = strings.Trim(wideFile.ReplaceAllString(name, "_"), "._")
	if e := strings.ToLower(path.Ext(name)); e == ".xsd" || e == ".wsdl" {
		ext = path.Ext(name)
		name = strings.TrimSuffix(name, ext)
	} else if strings.HasSuffix(strings.ToLower(name), "wsdl") {
		ext = ".wsdl"
	}
	if name == "" {
		name = "part"
	}
	if len(name) > 80 {
		name = name[:80]
	}
	for i := 1; ; i++ {
		n := name + ext
		if i > 1 {
			n = fmt.Sprintf("%s-%d%s", name, i, ext)
		}
		if _, ok := used[strings.ToLower(n)]; !ok {
			used[strings.ToLower(n)] = loc
			return n
		}
	}
}

// Build follows every import from root and stores the parts by local name.
func Build(root string, fetch func(loc string) (string, error)) (*Set, error) {
	root = normal(root)
	names, used := map[string]string{}, map[string]string{}
	set := &Set{Files: map[string]string{}}
	var add func(loc string) (string, error)
	add = func(loc string) (string, error) {
		if n, ok := names[loc]; ok {
			return n, nil
		}
		if len(names) >= maxParts {
			return "", fmt.Errorf("the WSDL has more than %d parts", maxParts)
		}
		text, err := fetch(loc)
		if err != nil {
			return "", err
		}
		n := localName(loc, used)
		names[loc] = n
		var bad error
		text = importRef.ReplaceAllStringFunc(comments.ReplaceAllString(text, ""), func(m string) string {
			g := importRef.FindStringSubmatch(m)
			ref := html.UnescapeString(g[2][1 : len(g[2])-1])
			if ref == "" {
				return m
			}
			ln, err := add(resolve(loc, ref))
			if err != nil {
				if bad == nil {
					bad = fmt.Errorf("import %s: %w", ref, err)
				}
				return m
			}
			return g[1] + `"` + ln + `"`
		})
		if bad != nil {
			return "", bad
		}
		set.Files[n] = text
		return n, nil
	}
	var err error
	set.Root, err = add(root)
	return set, err
}

// FromCache builds a set from documents that are already in memory.
func FromCache(root string, parts map[string]string) (*Set, error) {
	m := map[string]string{}
	for k, v := range parts {
		m[strings.ToLower(normal(k))] = v
	}
	return Build(root, func(loc string) (string, error) {
		if t, ok := m[strings.ToLower(loc)]; ok {
			return t, nil
		}
		return "", fmt.Errorf("%s is not in the saved WSDL", loc)
	})
}

// Load reads from a file path or an http(s) URL.
func Load(ctx context.Context, loc string, skipTLS bool) (*Set, error) {
	c := &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSClientConfig: &tls.Config{InsecureSkipVerify: skipTLS}}}
	remote := strings.HasPrefix(normal(loc), "http")
	return Build(loc, func(l string) (string, error) {
		if strings.HasPrefix(l, "file:///") {
			if remote {
				return "", fmt.Errorf("a WSDL from the network may not read local files (%s)", l)
			}
			b, err := os.ReadFile(filepath.FromSlash(l[8:]))
			return string(b), err
		}
		req, err := http.NewRequestWithContext(ctx, "GET", l, nil)
		if err != nil {
			return "", err
		}
		res, err := c.Do(req)
		if err != nil {
			return "", err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return "", fmt.Errorf("%s answered %s", l, res.Status)
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
		return string(b), err
	})
}

// ReadDir loads a set that was saved in a project.
func ReadDir(dir, root string) (*Set, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	s := &Set{Files: map[string]string{}, Root: root}
	for _, e := range es {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		s.Files[e.Name()] = string(b)
	}
	if _, ok := s.Files[root]; !ok {
		return nil, fmt.Errorf("WSDL file %s is missing", root)
	}
	return s, nil
}

var soapAddress = regexp.MustCompile(`(<(?:[\w.-]+:)?address\b[^>]*?\blocation\s*=\s*)("[^"]*"|'[^']*')`)

// Serve returns one part with its links pointing at a running mock.
func (s *Set) Serve(part, mockURL string) (string, bool) {
	if part == "" {
		part = s.Root
	}
	t, ok := s.Files[part]
	if !ok {
		return "", false
	}
	esc := func(v string) string { return `"` + html.EscapeString(v) + `"` }
	t = importRef.ReplaceAllStringFunc(t, func(m string) string {
		g := importRef.FindStringSubmatch(m)
		n := g[2][1 : len(g[2])-1]
		if _, ok := s.Files[n]; !ok {
			return m
		}
		return g[1] + esc(mockURL+"?WSDL&part="+url.QueryEscape(n))
	})
	return soapAddress.ReplaceAllStringFunc(t, func(m string) string {
		return soapAddress.FindStringSubmatch(m)[1] + esc(mockURL)
	}), true
}
