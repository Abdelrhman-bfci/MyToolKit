package logs

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
)

var jsonTokenRx = regexp.MustCompile(`"(?:\\.|[^"\\])*"|[^\s{}\[\],:"]+|[{}[\],:]`)

// PrettyJSON indents a document without reading it into values: a long
// transaction id keeps its exact spelling and a duplicate key stays visible.
func PrettyJSON(raw string) (string, error) {
	if !json.Valid([]byte(raw)) {
		return "", errors.New("this is not valid JSON")
	}
	tokens := jsonTokenRx.FindAllString(raw, -1)
	var out strings.Builder
	depth := 0
	newline := func() {
		out.WriteString("\n")
		out.WriteString(strings.Repeat("  ", min(depth, 80)))
	}
	for i, token := range tokens {
		switch token {
		case "{", "[":
			out.WriteString(token)
			depth++
			if i+1 < len(tokens) && tokens[i+1] != "}" && tokens[i+1] != "]" {
				newline()
			}
		case "}", "]":
			depth--
			if i > 0 && tokens[i-1] != "{" && tokens[i-1] != "[" {
				newline()
			}
			out.WriteString(token)
		case ",":
			out.WriteString(",")
			newline()
		case ":":
			out.WriteString(": ")
		default:
			out.WriteString(token)
		}
	}
	return out.String(), nil
}

var xmlTokenRx = regexp.MustCompile(`(?s)<!--.*?-->|<!\[CDATA\[.*?\]\]>|<\?.*?\?>|<!DOCTYPE[^>]*>|<(?:[^'">]|"[^"]*"|'[^']*')*>|[^<]+`)

// PrettyXML indents a complete document by its own tokens, so attribute
// spelling and entity references stay exactly as logged. An element that only
// holds text stays on one line. Invalid XML and a DOCTYPE are refused.
func PrettyXML(raw string) (string, error) {
	if strings.Contains(strings.ToUpper(raw), "<!DOCTYPE") {
		return "", errors.New("DOCTYPE")
	}
	if err := validXML(raw); err != nil {
		return "", err
	}
	tokens := xmlTokenRx.FindAllString(raw, -1)
	var out strings.Builder
	depth := 0
	indent := func() {
		out.WriteString("\n")
		out.WriteString(strings.Repeat("  ", min(depth, 80)))
	}
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		trimmed := strings.TrimSpace(token)
		if trimmed == "" {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "</"):
			depth--
			if depth < 0 {
				depth = 0
			}
			indent()
			out.WriteString(trimmed)
		case strings.HasPrefix(trimmed, "<?"), strings.HasPrefix(trimmed, "<!"):
			if out.Len() > 0 {
				indent()
			}
			out.WriteString(trimmed)
		case strings.HasPrefix(trimmed, "<"):
			selfClosing := strings.HasSuffix(trimmed, "/>")
			if out.Len() > 0 {
				indent()
			}
			out.WriteString(trimmed)
			if selfClosing {
				continue
			}
			// An element that holds only text stays on its own line.
			if i+2 < len(tokens) && isTextToken(tokens[i+1]) && strings.HasPrefix(strings.TrimSpace(tokens[i+2]), "</") {
				out.WriteString(strings.TrimSpace(tokens[i+1]))
				out.WriteString(strings.TrimSpace(tokens[i+2]))
				i += 2
				continue
			}
			depth++
		default:
			indent()
			out.WriteString(trimmed)
		}
	}
	return out.String(), nil
}

func isTextToken(token string) bool {
	trimmed := strings.TrimSpace(token)
	return trimmed != "" && !strings.HasPrefix(trimmed, "<")
}

func validXML(raw string) error {
	dec := xml.NewDecoder(strings.NewReader(raw))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.New("this is not valid XML")
		}
	}
}

// FormatLogXML indents every complete XML document inside a block of log text
// and leaves every other line exactly as it was. A broken document is skipped
// rather than swallowing the records after it.
func FormatLogXML(text string) string {
	var out strings.Builder
	depth := 0
	start := -1
	last := 0
	for _, loc := range xmlTagRx.FindAllStringIndex(text, -1) {
		tag := text[loc[0]:loc[1]]
		trimmed := strings.TrimSpace(tag)
		switch {
		case strings.HasPrefix(trimmed, "<?"), strings.HasPrefix(trimmed, "<!"):
			continue
		case strings.HasPrefix(trimmed, "</"):
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 && start >= 0 {
				document := text[start:loc[1]]
				if formatted, err := PrettyXML(document); err == nil {
					out.WriteString(text[last:start])
					out.WriteString(formatted)
					last = loc[1]
				}
				start = -1
			}
		case strings.HasSuffix(trimmed, "/>"):
			if depth == 0 && start < 0 {
				// A single self-closed element is a complete document.
				if formatted, err := PrettyXML(trimmed); err == nil {
					out.WriteString(text[last:loc[0]])
					out.WriteString(formatted)
					last = loc[1]
				}
			}
		default:
			if depth == 0 {
				start = loc[0]
			}
			depth++
		}
	}
	out.WriteString(text[last:])
	return out.String()
}

var xmlTagRx = regexp.MustCompile(`(?s)<!--.*?-->|<!\[CDATA\[.*?\]\]>|<\?.*?\?>|<!DOCTYPE[^>]*>|<(?:[^'">]|"[^"]*"|'[^']*')*>`)
