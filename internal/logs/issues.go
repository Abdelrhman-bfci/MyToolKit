package logs

import "sort"

// IssueGroup is one kind of issue counted across every flow in a log. Flowline
// showed issues one flow at a time; this is the same evidence gathered, so a
// reviewer can see that one code fired 40 times in 12 flows without opening 12
// flows.
type IssueGroup struct {
	Key     string     `json:"key"`
	Kind    string     `json:"kind"`
	Service string     `json:"service,omitempty"`
	Code    string     `json:"code,omitempty"`
	Status  string     `json:"status,omitempty"`
	Message string     `json:"message,omitempty"`
	Site    string     `json:"site,omitempty"`
	HTTP    string     `json:"http,omitempty"`
	Count   int        `json:"count"`
	Flows   int        `json:"flows"`
	First   *int64     `json:"first,omitempty"`
	Last    *int64     `json:"last,omitempty"`
	Hits    []IssueHit `json:"hits"`
}

// IssueHit is one flow an issue was seen in, so the group can be opened.
type IssueHit struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
	Code  string `json:"code"`
	Start *int64 `json:"start,omitempty"`
	Line  int    `json:"line,omitempty"`
}

// IssueReport is every issue in the open logs, grouped by type.
type IssueReport struct {
	Total   int          `json:"total"`
	Flows   int          `json:"flows"`
	Scanned int          `json:"scanned"`
	Groups  []IssueGroup `json:"groups"`
}

// IssueKey names one kind of issue. The message is left out because it often
// carries a request id or a value, which would split one problem into many.
func IssueKey(e *Event) string {
	key := e.Kind
	for _, part := range []string{e.Code, e.Status, e.Service, e.HTTP, e.Site} {
		key += "\x00" + part
	}
	return key
}

// CollectIssues groups the issues of every flow by type, newest hit first
// inside each group and the most frequent group first overall.
func CollectIssues(flows []*Flow) *IssueReport {
	report := &IssueReport{Scanned: len(flows)}
	byKey := map[string]*IssueGroup{}
	perFlow := map[string]map[int]bool{}
	for index, flow := range flows {
		if flow == nil {
			continue
		}
		for _, issue := range flow.Issues {
			if issue == nil {
				continue
			}
			key := IssueKey(issue)
			group := byKey[key]
			if group == nil {
				group = &IssueGroup{
					Key:     key,
					Kind:    issue.Kind,
					Service: issue.Service,
					Code:    issue.Code,
					Status:  issue.Status,
					Message: issue.StatusMessage,
					Site:    issue.Site,
					HTTP:    issue.HTTP,
					Hits:    []IssueHit{},
				}
				byKey[key] = group
				perFlow[key] = map[int]bool{}
			}
			if group.Message == "" {
				group.Message = issue.StatusMessage
			}
			group.Count++
			report.Total++
			if flow.Start != nil {
				if group.First == nil || *flow.Start < *group.First {
					group.First = flow.Start
				}
				if group.Last == nil || *flow.Start > *group.Last {
					group.Last = flow.Start
				}
			}
			if !perFlow[key][index] {
				perFlow[key][index] = true
				group.Flows++
			}
			if len(group.Hits) < 200 {
				group.Hits = append(group.Hits, IssueHit{Index: index, ID: flow.ID, Code: flow.Code, Start: flow.Start, Line: issue.Line})
			}
		}
	}
	for _, group := range byKey {
		report.Groups = append(report.Groups, *group)
	}
	sort.SliceStable(report.Groups, func(i, j int) bool {
		a, b := report.Groups[i], report.Groups[j]
		if a.Flows != b.Flows {
			return a.Flows > b.Flows
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Key < b.Key
	})
	for i := range report.Groups {
		hits := report.Groups[i].Hits
		sort.SliceStable(hits, func(a, b int) bool {
			left, right := hits[a].Start, hits[b].Start
			if left == nil || right == nil {
				return hits[a].Index > hits[b].Index
			}
			return *left > *right
		})
	}
	report.Flows = 0
	for _, flow := range flows {
		if flow != nil && len(flow.Issues) > 0 {
			report.Flows++
		}
	}
	return report
}
