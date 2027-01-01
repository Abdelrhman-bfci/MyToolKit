package logs

import (
	"encoding/json"
	"errors"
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
