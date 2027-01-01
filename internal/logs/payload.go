package logs

import (
	"regexp"
	"strings"
)

// body is one log record's payload while it is being captured. A record may
// span many physical lines, so capture stops at the end of the document and
// never swallows an unrelated trace or stack dump.
type body struct {
	raw    string
	line   int
	format string
	prefix string
	depth  int
	quoted bool
	escape bool
	done   bool
	root   string
}

var (
	payloadPrefixRx = regexp.MustCompile(`(?i)request|response|payload|body|message|json|\bUID\b`)
	xmlRootRx       = regexp.MustCompile(`<([A-Za-z_][\w:.-]*)[\s/>]`)
	selfClosedRx    = regexp.MustCompile(`^<[^<>]+/>\s*$`)
)

// payloadStart finds where a payload begins and which format it is.
func payloadStart(text string) (int, string) {
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '<':
			if strings.HasPrefix(text[i:], "<?xml") {
				end := i + 5
				if end >= len(text) || !isWordByte(text[end]) {
					return i, "XML"
				}
			}
			j := i + 1
			if j < len(text) && (isLetter(text[j]) || text[j] == '_') {
				k := j
				for k < len(text) && (isWordByte(text[k]) || text[k] == ':' || text[k] == '.' || text[k] == '-') {
					k++
				}
				if k < len(text) {
					switch text[k] {
					case ' ', '\t', '\r', '\n', '/', '>':
						return i, "XML"
					}
				}
			}
		case '{', '[':
			j := i + 1
			for j < len(text) && isSpaceByte(text[j]) {
				j++
			}
			if j >= len(text) {
				return i, "JSON"
			}
			if text[j] == '"' || text[j] == '{' {
				return i, "JSON"
			}
			if c == '[' {
				switch text[j] {
				case '[', ']', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '-':
					return i, "JSON"
				}
				if strings.HasPrefix(text[j:], "true") || strings.HasPrefix(text[j:], "false") || strings.HasPrefix(text[j:], "null") {
					return i, "JSON"
				}
			}
		}
	}
	return -1, ""
}

// captureBody adds one physical line to the record's payload. It does nothing
// when the record has no payload or the payload is already complete.
func captureBody(b **body, text string, line int) {
	state := *b
	if state != nil && state.done {
		return
	}
	if state == nil {
		start, format := payloadStart(text)
		if start < 0 {
			return
		}
		prefix := text[:start]
		if format == "JSON" && strings.TrimSpace(prefix) != "" && !payloadPrefixRx.MatchString(prefix) {
			return
		}
		state = &body{line: line, format: format, prefix: prefix}
		*b = state
		text = text[start:]
	} else {
		state.raw += "\n"
	}
	if state.format == "XML" {
		state.raw += text
		if state.root == "" {
			if m := xmlRootRx.FindStringSubmatch(state.raw); m != nil {
				state.root = m[1]
			}
		}
		if state.root == "" {
			return
		}
		closing := "</" + state.root + ">"
		if end := strings.LastIndex(text, closing); end >= 0 {
			// Only the closing element ends the document, not a nested tag.
			if !strings.HasPrefix(strings.TrimSpace(text[end+len(closing):]), "<") {
				state.raw = state.raw[:len(state.raw)-len(text)+end+len(closing)]
			}
			state.done = true
		} else if selfClosedRx.MatchString(state.raw) {
			state.done = true
		}
		return
	}
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case state.escape:
			state.escape = false
		case ch == '\\' && state.quoted:
			state.escape = true
		case ch == '"':
			state.quoted = !state.quoted
		case !state.quoted:
			if ch == '{' || ch == '[' {
				state.depth++
			}
			if ch == '}' || ch == ']' {
				state.depth--
				if state.depth == 0 {
					state.done = true
					text = text[:i+1]
					state.raw += text
					return
				}
			}
		}
	}
	state.raw += text
}

// identity is what a payload says about which request it belongs to.
type identity struct {
	code    string
	request string
	async   string
	kind    string
}

var (
	prefixMsgCodeRx     = regexp.MustCompile(`(?i)Msg Code:\s*([\w.-]+)`)
	prefixRequestUIDRx  = regexp.MustCompile(`(?i)Request UID:\s*([\w-]+)`)
	prefixAsyncUIDRx    = regexp.MustCompile(`(?i)Async UID:\s*([\w-]+)`)
	codeRequestSuffixRx = regexp.MustCompile(`(?i)Rq$`)
	codeReplySuffixRx   = regexp.MustCompile(`(?i)Rs$`)
	requestUIDWordRx    = regexp.MustCompile(`(?i)request uid`)
	payloadDirectionRx  = regexp.MustCompile(`(?i)\b(request|response)\b`)
)

func firstSub(rx *regexp.Regexp, text string) string {
	if m := rx.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

func (b *body) field(names string) string {
	var rx *regexp.Regexp
	if b.format == "XML" {
		rx = regexp.MustCompile(`(?i)<(?:[\w.-]+:)?(?:` + names + `)>\s*([\w.-]{1,96})\s*<`)
	} else {
		rx = regexp.MustCompile(`(?i)"(?:` + names + `)"\s*:\s*"([\w.-]{1,96})"`)
	}
	return firstSub(rx, b.raw)
}

func (b *body) identity() identity {
	code := b.field("msgCode|messageCode")
	if code == "" {
		code = firstSub(prefixMsgCodeRx, b.prefix)
	}
	request := b.field("rqUID|request_?UID")
	if request == "" {
		request = firstSub(prefixRequestUIDRx, b.prefix)
	}
	kind := ""
	switch {
	case codeRequestSuffixRx.MatchString(code):
		kind = "request"
	case codeReplySuffixRx.MatchString(code):
		kind = "response"
	default:
		clean := requestUIDWordRx.ReplaceAllString(b.prefix, "")
		kind = strings.ToLower(firstSub(payloadDirectionRx, clean))
	}
	async := b.field("asyncRqUID|async_?UID")
	if async == "" {
		async = firstSub(prefixAsyncUIDRx, b.prefix)
	}
	return identity{code: code, request: strings.ToLower(request), async: strings.ToLower(async), kind: kind}
}

// indexBodies keeps every distinct payload once. Identical bodies share one id,
// so a comparison can spot a changed body without copying it around.
func indexBodies(flows []*Flow) map[int]string {
	bodies := map[int]string{}
	ids := map[string]int{}
	valueIDs := map[string]int{}
	for _, f := range flows {
		for _, e := range f.Events {
			if e.Payload == nil || e.Payload.Raw == "" {
				continue
			}
			raw := e.Payload.Raw
			// The body is kept once, by id. The window asks for it when it
			// needs it, so a long log never carries every payload to the page.
			e.Payload.Raw = ""
			id, seen := ids[raw]
			if !seen {
				key := payloadKey(raw)
				valueID, ok := valueIDs[key]
				if !ok {
					valueID = len(valueIDs)
					valueIDs[key] = valueID
				}
				id = len(bodies)
				ids[raw] = id
				bodies[id] = raw
				e.Payload.ID = id
				e.Payload.ValueID = valueID
			} else {
				e.Payload.ID = id
				e.Payload.ValueID = valueIDs[payloadKey(raw)]
			}
		}
	}
	return bodies
}

// uniqueSources keeps two files with the same name apart.
func uniqueSources(names []string) []string {
	used := map[string]bool{}
	out := make([]string, len(names))
	for i, name := range names {
		source := name
		for n := 2; used[source]; n++ {
			source = name + " (" + itoa(n) + ")"
		}
		used[source] = true
		out[i] = source
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
