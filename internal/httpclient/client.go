// Package httpclient sends SOAP and REST requests.
package httpclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
	"software.sslmate.com/src/go-pkcs12"

	"mytoolkit/internal/project"
	"mytoolkit/internal/secrets"
)

type Result struct {
	Method      string       `json:"method"`
	URL         string       `json:"url"`
	SentHeaders []project.KV `json:"sentHeaders"`
	SentBody    string       `json:"sentBody"`
	Status      int          `json:"status"`
	StatusText  string       `json:"statusText"`
	Headers     []project.KV `json:"headers"`
	Body        string       `json:"body"`
	Binary      bool         `json:"binary"`
	Size        int          `json:"size"`
	Truncated   bool         `json:"truncated"`
	Ms          int64        `json:"ms"`
	Error       string       `json:"error,omitempty"`
}

const maxBody = 50 << 20

// Prepared is a request after placeholders, authentication and headers.
type Prepared struct {
	Method, URL string
	Headers     []project.KV
	Body        string
}

// Prepare fills the request. expand fills ${...} placeholders.
func Prepare(r project.Request, body string, expand func(string) (string, error)) (*Prepared, error) {
	var bad error
	x := func(s string) string {
		v, err := expand(s)
		if err != nil && bad == nil {
			bad = err
		}
		return v
	}
	p := &Prepared{Method: strings.ToUpper(strings.TrimSpace(r.Method)), Body: x(body)}
	if p.Method == "" {
		p.Method = "POST"
	}
	raw := strings.TrimSpace(x(r.URL))
	for _, v := range r.PathParams {
		if !v.Disabled {
			raw = strings.ReplaceAll(raw, "{"+v.Name+"}", url.PathEscape(x(v.Value)))
		}
	}
	if raw != "" && !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("the address is not valid: %w", err)
	}
	if u.Host == "" {
		return nil, errors.New("enter an address first")
	}
	var qs []string
	if u.RawQuery != "" {
		qs = append(qs, u.RawQuery)
	}
	for _, v := range r.Query {
		if !v.Disabled && v.Name != "" {
			qs = append(qs, url.QueryEscape(x(v.Name))+"="+url.QueryEscape(x(v.Value)))
		}
	}
	u.RawQuery = strings.Join(qs, "&")
	p.URL = u.String()

	has := map[string]bool{}
	for _, h := range r.Headers {
		if !h.Disabled && h.Name != "" {
			p.Headers = append(p.Headers, project.KV{Name: x(h.Name), Value: x(h.Value)})
			has[strings.ToLower(h.Name)] = true
		}
	}
	add := func(n, v string) {
		if !has[strings.ToLower(n)] {
			p.Headers = append(p.Headers, project.KV{Name: n, Value: v})
		}
	}
	if r.Kind == "soap" {
		act := x(r.SoapAction)
		if r.SoapVersion == "1.2" {
			ct := "application/soap+xml;charset=UTF-8"
			if act != "" {
				ct += `;action="` + act + `"`
			}
			add("Content-Type", ct)
		} else {
			add("Content-Type", "text/xml;charset=UTF-8")
			add("SOAPAction", `"`+act+`"`)
		}
	} else if p.Body != "" && r.MediaType != "" {
		add("Content-Type", r.MediaType)
	}
	pw, err := secrets.Reveal(r.Auth.Password)
	if err != nil {
		return nil, err
	}
	user, pw := x(r.Auth.Username), x(pw)
	switch r.Auth.Type {
	case "basic":
		add("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+pw)))
	case "wsse-text", "wsse-digest":
		p.Body, err = addWSSE(p.Body, user, pw, r.Auth.Type == "wsse-digest", time.Now())
		if err != nil {
			return nil, err
		}
	}
	return p, bad
}

var headerTag = regexp.MustCompile(`<((?:[\w.-]+:)?)Header(\s[^>]*?)?(/?)>`)
var envTag = regexp.MustCompile(`<((?:[\w.-]+:)?)Envelope(\s[^>]*)?>`)

func addWSSE(body, user, pw string, digest bool, now time.Time) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	const base = "http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-"
	created := now.UTC().Format("2006-01-02T15:04:05.000Z")
	typ, val := "PasswordText", html.EscapeString(pw)
	if digest {
		h := sha1.Sum([]byte(string(nonce) + created + pw))
		typ, val = "PasswordDigest", base64.StdEncoding.EncodeToString(h[:])
	}
	sec := `<wsse:Security xmlns:wsse="` + base + `wssecurity-secext-1.0.xsd" xmlns:wsu="` + base + `wssecurity-utility-1.0.xsd"><wsse:UsernameToken>` +
		`<wsse:Username>` + html.EscapeString(user) + `</wsse:Username>` +
		`<wsse:Password Type="` + base + `username-token-profile-1.0#` + typ + `">` + val + `</wsse:Password>` +
		`<wsse:Nonce EncodingType="` + base + `soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(nonce) + `</wsse:Nonce>` +
		`<wsu:Created>` + created + `</wsu:Created></wsse:UsernameToken></wsse:Security>`
	if m := headerTag.FindStringSubmatchIndex(body); m != nil {
		pre, at := body[m[2]:m[3]], ""
		if m[4] >= 0 {
			at = body[m[4]:m[5]]
		}
		open := "<" + pre + "Header" + at + ">"
		if m[6] != m[7] { // <Header/>
			return body[:m[0]] + open + sec + "</" + pre + "Header>" + body[m[1]:], nil
		}
		return body[:m[1]] + sec + body[m[1]:], nil
	}
	if m := envTag.FindStringSubmatchIndex(body); m != nil {
		pre := body[m[2]:m[3]]
		return body[:m[1]] + "<" + pre + "Header>" + sec + "</" + pre + "Header>" + body[m[1]:], nil
	}
	return "", errors.New("WS-Security needs a SOAP Envelope in the body")
}

func clientCert(r project.Request) (*tls.Certificate, error) {
	if r.ClientCert == "" {
		return nil, nil
	}
	b, err := os.ReadFile(r.ClientCert)
	if err != nil {
		return nil, fmt.Errorf("client certificate: %w", err)
	}
	if e := strings.ToLower(filepath.Ext(r.ClientCert)); e == ".p12" || e == ".pfx" {
		pw, err := secrets.Reveal(r.CertPassword)
		if err != nil {
			return nil, err
		}
		key, leaf, chain, err := pkcs12.DecodeChain(b, pw)
		if err != nil {
			return nil, fmt.Errorf("client certificate: %w", err)
		}
		c := &tls.Certificate{PrivateKey: key, Leaf: leaf, Certificate: [][]byte{leaf.Raw}}
		for _, x := range chain {
			c.Certificate = append(c.Certificate, x.Raw)
		}
		return c, nil
	}
	k := b
	if r.ClientKey != "" {
		if k, err = os.ReadFile(r.ClientKey); err != nil {
			return nil, fmt.Errorf("client key: %w", err)
		}
	}
	if blk, _ := pem.Decode(k); blk != nil && x509.IsEncryptedPEMBlock(blk) { //nolint:staticcheck
		return nil, errors.New("this key file has a password; use a .p12 file instead")
	}
	c, err := tls.X509KeyPair(b, k)
	if err != nil {
		return nil, fmt.Errorf("client certificate: %w", err)
	}
	return &c, nil
}

// Send never returns an error: a failure is in Result.Error with what was sent.
func Send(ctx context.Context, r project.Request, p *Prepared) *Result {
	res := &Result{Method: p.Method, URL: p.URL, SentHeaders: p.Headers, SentBody: p.Body, Headers: []project.KV{}}
	fail := func(err error) *Result {
		switch {
		case errors.Is(err, context.Canceled):
			res.Error = "Cancelled"
		case errors.Is(err, context.DeadlineExceeded):
			res.Error = fmt.Sprintf("No answer within %d ms", timeout(r).Milliseconds())
		default:
			res.Error = err.Error()
		}
		return res
	}
	tc := &tls.Config{}
	if r.SkipTLS {
		// Internal servers that need this option often also use old TLS.
		tc.InsecureSkipVerify = true
		tc.MinVersion = tls.VersionTLS10
		for _, c := range append(tls.CipherSuites(), tls.InsecureCipherSuites()...) {
			tc.CipherSuites = append(tc.CipherSuites, c.ID)
		}
	}
	if c, err := clientCert(r); err != nil {
		return fail(err)
	} else if c != nil {
		tc.Certificates = []tls.Certificate{*c}
	}
	tr := &http.Transport{TLSClientConfig: tc, DisableKeepAlives: true, Proxy: http.ProxyFromEnvironment}
	switch px := strings.TrimSpace(r.Proxy); px {
	case "":
	case "none":
		tr.Proxy = nil
	default:
		if !strings.Contains(px, "://") {
			px = "http://" + px
		}
		u, err := url.Parse(px)
		if err != nil {
			return fail(fmt.Errorf("the proxy address is not valid: %w", err))
		}
		tr.Proxy = http.ProxyURL(u)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout(r))
	defer cancel()
	var rd io.Reader
	if p.Body != "" {
		rd = strings.NewReader(p.Body)
	}
	req, err := http.NewRequestWithContext(ctx, p.Method, p.URL, rd)
	if err != nil {
		return fail(err)
	}
	for _, h := range p.Headers {
		if strings.EqualFold(h.Name, "host") {
			req.Host = h.Value
			continue
		}
		// Keep the spelling the user typed, such as SOAPAction.
		req.Header[h.Name] = append(req.Header[h.Name], h.Value)
	}
	start := time.Now()
	c := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		res.Ms = time.Since(start).Milliseconds()
		return fail(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	res.Ms = time.Since(start).Milliseconds()
	res.Status, res.StatusText = resp.StatusCode, resp.Status
	for k, vs := range resp.Header {
		for _, v := range vs {
			res.Headers = append(res.Headers, project.KV{Name: k, Value: v})
		}
	}
	if len(b) > maxBody {
		b, res.Truncated = b[:maxBody], true
	}
	res.Size = len(b)
	res.Body, res.Binary = decode(b, resp.Header.Get("Content-Type"))
	if err != nil {
		return fail(err)
	}
	return res
}

func timeout(r project.Request) time.Duration {
	if r.TimeoutMs > 0 {
		return time.Duration(r.TimeoutMs) * time.Millisecond
	}
	return 2 * time.Minute
}

func decode(b []byte, ct string) (string, bool) {
	if i := strings.Index(strings.ToLower(ct), "charset="); i >= 0 {
		cs := strings.Trim(strings.TrimSpace(strings.SplitN(ct[i+8:], ";", 2)[0]), `"'`)
		if !strings.EqualFold(cs, "utf-8") {
			if rd, err := charset.NewReaderLabel(cs, bytes.NewReader(b)); err == nil {
				if d, err := io.ReadAll(rd); err == nil {
					return string(d), false
				}
			}
		}
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return base64.StdEncoding.EncodeToString(b), true
	}
	return string(b), false
}

// Curl gives the same request as a command for a POSIX shell.
func (p *Prepared) Curl(skipTLS bool) string {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	var sb strings.Builder
	sb.WriteString("curl -X " + p.Method + " " + q(p.URL))
	if skipTLS {
		sb.WriteString(" -k")
	}
	for _, h := range p.Headers {
		sb.WriteString(" \\\n  -H " + q(h.Name+": "+h.Value))
	}
	if p.Body != "" {
		sb.WriteString(" \\\n  --data-binary " + q(p.Body))
	}
	return sb.String()
}
