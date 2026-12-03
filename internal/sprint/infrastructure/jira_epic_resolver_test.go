package infrastructure

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/helmedeiros/digital-asset-capitalization/internal/sprint/domain"
)

// epicJiraServer answers the field lookup and key-in searches: A-1 is a task
// under epic E-1, A-2 a subtask of A-1 (so two hops to the epic), A-3 has no
// parent, E-1 is the epic.
func epicJiraAdapter(t *testing.T, searches *[]string) *JiraAdapter {
	t.Helper()
	return epicAdapterFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fieldAPIPath {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		jql := r.URL.Query().Get("jql")
		*searches = append(*searches, jql)
		var issues []string
		if jql == "key in (E-1)" {
			issues = append(issues, `{"key":"E-1","fields":{"labels":["other","IAS38-CapEx"]}}`)
		} else if strings.Contains(jql, "A-1") && strings.Contains(jql, "A-2") {
			issues = append(issues,
				`{"key":"A-1","fields":{"summary":"task","issuetype":{"name":"Task"},"parent":{"key":"E-1","fields":{"summary":"Big epic","issuetype":{"name":"Epic"}}}}}`,
				`{"key":"A-2","fields":{"summary":"sub","issuetype":{"name":"Sub-task"},"parent":{"key":"A-1","fields":{"summary":"task","issuetype":{"name":"Task"}}}}}`,
				`{"key":"A-3","fields":{"summary":"loose","issuetype":{"name":"Task"}}}`)
		} else if strings.Contains(jql, "A-1") {
			issues = append(issues, `{"key":"A-1","fields":{"summary":"task","issuetype":{"name":"Task"},"parent":{"key":"E-1","fields":{"summary":"Big epic","issuetype":{"name":"Epic"}}}}}`)
		}
		_, _ = w.Write([]byte(`{"issues":[` + strings.Join(issues, ",") + `]}`))
	}))
}

// epicAdapterFor builds an adapter against a fake Jira with the team files it needs.
func epicAdapterFor(t *testing.T, handler http.Handler) *JiraAdapter {
	t.Helper()
	t.Cleanup(setupTestFiles(t))
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return createTestJiraAdapter(t, server)
}

func TestJiraAdapter_ResolveEpics(t *testing.T) {
	var searches []string
	adapter := epicJiraAdapter(t, &searches)

	epics, err := adapter.ResolveEpics([]string{"A-1", "A-2", "A-3"})

	require.NoError(t, err)
	assert.Equal(t, domain.EpicRef{Key: "E-1", Name: "Big epic", Accounting: "CapEx"}, epics["A-1"], "direct epic parent")
	assert.Equal(t, domain.EpicRef{Key: "E-1", Name: "Big epic", Accounting: "CapEx"}, epics["A-2"], "subtask follows its parent task up to the epic")
	_, has := epics["A-3"]
	assert.False(t, has, "no parent, no epic")
	assert.Len(t, searches, 3, "one search for the issues, one for the subtask's parent, one for the epic labels")
}

func TestJiraAdapter_ResolveEpics_NoKeys(t *testing.T) {
	var searches []string
	adapter := epicJiraAdapter(t, &searches)

	epics, err := adapter.ResolveEpics(nil)

	require.NoError(t, err)
	assert.Empty(t, epics)
	assert.Empty(t, searches)
}

func TestJiraAdapter_ResolveEpics_JiraError(t *testing.T) {
	adapter := epicAdapterFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fieldAPIPath {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))

	_, err := adapter.ResolveEpics([]string{"A-1"})

	assert.Error(t, err)
}

func TestAccountingFromLabels(t *testing.T) {
	assert.Equal(t, "CapEx", accountingFromLabels([]string{"x", "IAS38-CapEx"}))
	assert.Equal(t, "OpEx", accountingFromLabels([]string{"ias38-opex"}))
	assert.Equal(t, "CapEx", accountingFromLabels([]string{"IAS38-OpEx", "IAS38-CapEx"}), "CapEx wins")
	assert.Equal(t, "", accountingFromLabels([]string{"x"}))
}
