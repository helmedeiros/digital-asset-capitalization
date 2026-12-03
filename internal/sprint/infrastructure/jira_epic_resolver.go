package infrastructure

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/helmedeiros/digital-asset-capitalization/internal/sprint/domain"
)

const (
	epicLookupBatch = 50
	epicLookupHops  = 3
	epicIssueType   = "epic"
	capExLabel      = "IAS38-CapEx"
	opExLabel       = "IAS38-OpEx"
)

// ResolveEpics finds the epic of each issue by following parent links: a task
// sits directly under its epic, a subtask under a task that sits under one.
// Issues that never reach an epic are left out of the result.
func (a *JiraAdapter) ResolveEpics(keys []string) (map[string]domain.EpicRef, error) {
	result := make(map[string]domain.EpicRef)
	// pending maps the issue still being followed to the originally requested keys
	pending := make(map[string][]string)
	for _, k := range keys {
		pending[k] = append(pending[k], k)
	}

	for hop := 0; hop < epicLookupHops && len(pending) > 0; hop++ {
		lookup := make([]string, 0, len(pending))
		for k := range pending {
			lookup = append(lookup, k)
		}
		sort.Strings(lookup)

		parents, err := a.fetchParents(lookup)
		if err != nil {
			return nil, err
		}

		next := make(map[string][]string)
		for key, origins := range pending {
			parent, ok := parents[key]
			if !ok {
				continue
			}
			if strings.EqualFold(parent.issueType, epicIssueType) {
				for _, origin := range origins {
					result[origin] = domain.EpicRef{Key: parent.key, Name: parent.summary}
				}
				continue
			}
			next[parent.key] = append(next[parent.key], origins...)
		}
		pending = next
	}
	return result, a.addEpicAccounting(result)
}

// addEpicAccounting reads each epic's IAS38 label so reports know whether the
// epic is CapEx or OpEx.
func (a *JiraAdapter) addEpicAccounting(result map[string]domain.EpicRef) error {
	seen := map[string]bool{}
	var keys []string
	for _, e := range result {
		if !seen[e.Key] {
			seen[e.Key] = true
			keys = append(keys, e.Key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	accounting := make(map[string]string, len(keys))
	for start := 0; start < len(keys); start += epicLookupBatch {
		end := min(start+epicLookupBatch, len(keys))
		jql := fmt.Sprintf("key in (%s)", strings.Join(keys[start:end], ","))
		jiraURL := fmt.Sprintf("%s/rest/api/3/search/jql?jql=%s&fields=labels&maxResults=%d",
			a.config.GetBaseURL(), url.QueryEscape(jql), epicLookupBatch)
		issues, err := a.httpClient.GetJiraIssues(jiraURL)
		if err != nil {
			return fmt.Errorf("failed to read the labels of %d epics: %w", end-start, err)
		}
		for _, issue := range issues {
			accounting[issue.Key] = accountingFromLabels(issue.Fields.Labels)
		}
	}
	for origin, e := range result {
		e.Accounting = accounting[e.Key]
		result[origin] = e
	}
	return nil
}

// accountingFromLabels reads the IAS38 label: CapEx wins if both are present.
func accountingFromLabels(labels []string) string {
	out := ""
	for _, l := range labels {
		switch {
		case strings.EqualFold(l, capExLabel):
			return "CapEx"
		case strings.EqualFold(l, opExLabel):
			out = "OpEx"
		}
	}
	return out
}

type parentRef struct {
	key, summary, issueType string
}

// fetchParents returns the parent of every given issue that has one.
func (a *JiraAdapter) fetchParents(keys []string) (map[string]parentRef, error) {
	out := make(map[string]parentRef, len(keys))
	for start := 0; start < len(keys); start += epicLookupBatch {
		end := min(start+epicLookupBatch, len(keys))
		jql := fmt.Sprintf("key in (%s)", strings.Join(keys[start:end], ","))
		jiraURL := fmt.Sprintf("%s/rest/api/3/search/jql?jql=%s&fields=parent&maxResults=%d",
			a.config.GetBaseURL(), url.QueryEscape(jql), epicLookupBatch)

		issues, err := a.httpClient.GetJiraIssues(jiraURL)
		if err != nil {
			return nil, fmt.Errorf("failed to look up parents of %d issues: %w", end-start, err)
		}
		for _, issue := range issues {
			if issue.Fields.Parent == nil {
				continue
			}
			p := issue.Fields.Parent
			out[issue.Key] = parentRef{key: p.Key, summary: p.Fields.Summary, issueType: p.Fields.IssueType.Name}
		}
	}
	return out, nil
}
