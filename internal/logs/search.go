package logs

import (
	"sort"
	"strings"
)

// BodyMatch is one place a search term was found inside a request or response
// body. Flowline searches flow fields only, so a value that only appears inside
// a payload - a PAN, an account, a voucher code - could not be found at all.
type BodyMatch struct {
	Index   int    `json:"index"`
	ID      string `json:"id"`
	Code    string `json:"code"`
	Where   string `json:"where"`
	Payload int    `json:"payload"`
	Label   string `json:"label,omitempty"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
	Count   int    `json:"count"`
}

// SearchBodies finds a term inside every request and response body the flows
// carry and reports it with the line it sits on, so the match can be shown
// rather than only counted. One match is reported per flow and body: the first
// line that matched, with how many lines matched in that body.
func SearchBodies(flows []*Flow, bodies map[int]string, query string) []BodyMatch {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" || len(bodies) == 0 {
		return nil
	}
	var matches []BodyMatch
	for index, flow := range flows {
		if flow == nil {
			continue
		}
		seen := map[int]bool{}
		for _, event := range flow.Events {
			if event == nil || event.Payload == nil || event.Payload.ID == 0 {
				continue
			}
			id := event.Payload.ID
			if seen[id] {
				continue
			}
			raw, ok := bodies[id]
			if !ok || raw == "" {
				continue
			}
			line, count, snippet := findInBody(raw, needle)
			if count == 0 {
				continue
			}
			seen[id] = true
			matches = append(matches, BodyMatch{
				Index:   index,
				ID:      flow.ID,
				Code:    flow.Code,
				Where:   whereOf(event),
				Payload: id,
				Label:   event.Code,
				Line:    line,
				Snippet: snippet,
				Count:   count,
			})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		left, right := flows[matches[i].Index], flows[matches[j].Index]
		if left.Start == nil || right.Start == nil {
			return matches[i].Index > matches[j].Index
		}
		return *left.Start > *right.Start
	})
	return matches
}

// whereOf names the side of the call a body belongs to.
func whereOf(event *Event) string {
	switch {
	case event.Direction == "request", event.Kind == "request":
		return "request"
	case event.Direction == "response", event.Kind == "response":
		return "response"
	}
	return "body"
}

// findInBody returns the first matching line number, how many lines matched and
// a short excerpt around the first match, on one line so it reads in a list.
func findInBody(raw, needle string) (int, int, string) {
	lines := strings.Split(raw, "\n")
	count, at := 0, 0
	for i, line := range lines {
		if strings.Contains(strings.ToLower(line), needle) {
			count++
			if count == 1 {
				at = i
			}
		}
	}
	if count == 0 {
		return 0, 0, ""
	}
	text := strings.TrimSpace(lines[at])
	// Keep the match in view: a long line is trimmed around it, not from its start.
	if lower := strings.ToLower(text); true {
		pos := strings.Index(lower, needle)
		start := 0
		if pos > 40 {
			start = pos - 40
		}
		end := start + 150
		if end > len(text) {
			end = len(text)
		}
		if start > 0 || end < len(text) {
			text = strings.TrimSpace(text[start:end])
		}
	}
	return at + 1, count, text
}
