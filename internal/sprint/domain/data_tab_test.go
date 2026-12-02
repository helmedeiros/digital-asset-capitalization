package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildDataTab(t *testing.T) {
	t.Parallel()

	header := []string{"sprint", "issueKey", "issueType", "issueTitle", "workType", "assetName", "status", "dateStarted", "dateCompleted", "tpdBusinessUnit", "workStream", "engineeringHours", "Ann", "Bob"}
	closed := SprintAllocation{Name: "S1", Start: time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC), Rows: [][]string{header,
		{"S1", "K-1", "Story", "Build it", "cap-development", "cap-asset-a", "Done", "", "", "", "", "0", "50.00%", "25.00%"},
		{"S1", "K-2", "Bug", "Fix it", "cap-maintenance", "cap-asset-b", "Done", "", "", "", "", "0", "", "100.00%"},
		{"S1", "K-3", "Task", "Look into it", "cap-discovery", "", "Done", "", "", "", "", "0", "10.00%", ""},
		{"S1", "K-4", "Task", "Untyped", "", "cap-asset-a", "Done", "", "", "", "", "0", "", "5.00%"},
	}}
	active := SprintAllocation{Name: "S2 (active)", Active: true, Start: time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC), Rows: [][]string{header,
		{"S2", "K-5", "Task", "Running", "cap-development", "cap-asset-a", "In Progress", "", "", "", "", "0", "100.00%", ""},
	}}
	epics := map[string]EpicRef{"K-1": {Key: "E-1", Name: "Epic one"}, "K-5": {Key: "E-1", Name: "Epic one"}}

	rows := BuildDataTab([]SprintAllocation{active, closed}, epics)

	require.Len(t, rows, 6, "header plus one row per issue")
	assert.Equal(t, DataTabHeader, rows[0])
	col := columnIndex(rows[0])

	k1 := rows[1]
	assert.Equal(t, "S1", k1[col["sprint"]], "sprint name without the (active) marker")
	assert.Equal(t, "2026-10-06", k1[col["sprint start"]])
	assert.Equal(t, "2026-10", k1[col["month"]])
	assert.Equal(t, "2026-Q4", k1[col["quarter"]])
	assert.Equal(t, "yes", k1[col["final"]])
	assert.Equal(t, "K-1", k1[col["issueKey"]])
	assert.Equal(t, "E-1", k1[col["epicKey"]])
	assert.Equal(t, "Epic one", k1[col["epic"]])
	assert.Equal(t, "cap-development", k1[col["workType"]])
	assert.Equal(t, "CapEx", k1[col["capex/opex"]])
	assert.Equal(t, "cap-asset-a", k1[col["asset"]])
	assert.Equal(t, "0.75", k1[col["person-sprints"]])

	assert.Equal(t, "OpEx", rows[2][col["capex/opex"]], "maintenance is OpEx")
	assert.Equal(t, "(no epic)", rows[2][col["epic"]])
	assert.Equal(t, "", rows[2][col["epicKey"]])

	assert.Equal(t, "OpEx", rows[3][col["capex/opex"]], "discovery is OpEx")
	assert.Equal(t, "(unassigned)", rows[3][col["asset"]])

	assert.Equal(t, "Unclassified", rows[4][col["capex/opex"]], "no work type")

	assert.Equal(t, "no", rows[5][col["final"]], "active sprint is not final")
	assert.Equal(t, "2026-11", rows[5][col["month"]])
}

func TestBuildDataTab_WithoutHoursColumn(t *testing.T) {
	t.Parallel()

	rows := BuildDataTab([]SprintAllocation{{Name: "S1", Start: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), Rows: [][]string{
		{"sprint", "issueKey", "workType", "assetName", "workStream", "Ann"},
		{"S1", "K-1", "cap-development", "cap-asset-a", "", "100.00%"},
	}}}, nil)

	require.Len(t, rows, 2)
	assert.Equal(t, "1", rows[1][columnIndex(rows[0])["person-sprints"]])
	assert.Equal(t, "2026-Q1", rows[1][columnIndex(rows[0])["quarter"]])
}

func TestBuildDataTab_Empty(t *testing.T) {
	t.Parallel()
	assert.Equal(t, [][]string{DataTabHeader}, BuildDataTab(nil, nil))
}

func TestBuildDataTab_UnwrapsGuardedIssueKeys(t *testing.T) {
	t.Parallel()

	rows := BuildDataTab([]SprintAllocation{{Name: "S1", Start: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), Rows: [][]string{
		{"sprint", "issueKey", "workType", "assetName", "workStream", "Ann"},
		{"S1", `="K-1"`, "cap-development", "cap-asset-a", "", "100.00%"},
	}}}, map[string]EpicRef{"K-1": {Key: "E-1", Name: "Epic one"}})

	col := columnIndex(rows[0])
	assert.Equal(t, "K-1", rows[1][col["issueKey"]], "the =\"KEY\" text guard used for CSV in Excel is dropped")
	assert.Equal(t, "Epic one", rows[1][col["epic"]], "so the epic lookup by plain key matches")
}

func TestIssueKey(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "K-1", IssueKey("K-1"))
	assert.Equal(t, "K-1", IssueKey(`="K-1"`))
	assert.Equal(t, "K-1", IssueKey(`  ="K-1" `))
	assert.Equal(t, "", IssueKey(""))
}

func TestBuildDataTab_FlagsOutOfWindowAndWontDoWork(t *testing.T) {
	t.Parallel()

	header := []string{"sprint", "issueKey", "workType", "assetName", "status", "dateStarted", "dateCompleted", "workStream", "Ann"}
	start := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	alloc := SprintAllocation{Name: "S1", Start: start, End: time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC), Rows: [][]string{header,
		{"S1", "K-1", "cap-development", "a", "Done", "2026-11-04", "2026-11-06", "", "50.00%"},
		{"S1", "K-2", "cap-maintenance", "a", "Done", "2026-10-09", "2026-10-09", "", "10.00%"},
		{"S1", "K-3", "cap-maintenance", "a", "Done", "2026-11-18", "", "", "10.00%"},
		{"S1", "K-4", "cap-maintenance", "a", "Won't Do", "2026-11-05", "2026-11-05", "", "10.00%"},
		{"S1", "K-5", "cap-maintenance", "a", "In Progress", "", "", "", "10.00%"},
		{"S1", "K-6", "cap-maintenance", "a", "WONT_DO", "2026-11-17", "2026-11-17", "", "10.00%"},
	}}

	rows := BuildDataTab([]SprintAllocation{alloc}, nil)
	col := columnIndex(rows[0])

	assert.Equal(t, "2026-11-04", rows[1][col["dateStarted"]])
	assert.Equal(t, "2026-11-06", rows[1][col["dateCompleted"]])
	assert.Equal(t, "yes", rows[1][col["in sprint window"]], "worked inside the sprint")
	assert.Equal(t, "no", rows[1][col["wont do"]])

	assert.Equal(t, "no", rows[2][col["in sprint window"]], "finished before the sprint started")
	assert.Equal(t, "no", rows[3][col["in sprint window"]], "started after the sprint ended")
	assert.Equal(t, "yes", rows[4][col["wont do"]])
	assert.Equal(t, "yes", rows[5][col["in sprint window"]], "no dates is treated as in the sprint")
	assert.Equal(t, "yes", rows[6][col["in sprint window"]], "the last day of the sprint is inside it")
	assert.Equal(t, "yes", rows[6][col["wont do"]], "WONT_DO spelling is recognised too")
}

func TestBuildDataTab_WindowWithoutSprintEnd(t *testing.T) {
	t.Parallel()

	rows := BuildDataTab([]SprintAllocation{{Name: "S1", Start: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC), Rows: [][]string{
		{"sprint", "issueKey", "workType", "assetName", "status", "dateStarted", "dateCompleted", "workStream", "Ann"},
		{"S1", "K-1", "cap-development", "a", "Done", "2027-01-01", "", "", "100.00%"},
	}}}, nil)

	assert.Equal(t, "yes", rows[1][columnIndex(rows[0])["in sprint window"]], "without an end date only the start is checked")
}

func TestBuildDataTab_CarriesEpicAccountingAndFlagsTheOperatorTicket(t *testing.T) {
	t.Parallel()

	header := []string{"sprint", "issueKey", "issueTitle", "workType", "assetName", "status", "Ann"}
	alloc := SprintAllocation{Name: "S1", Start: time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC), Rows: [][]string{header,
		{"S1", "K-1", "Discovery: x", "cap-discovery", "", "Done", "50.00%"},
		{"S1", "K-2", " Operator ", "cap-maintenance", "", "Done", "50.00%"},
	}}

	rows := BuildDataTab([]SprintAllocation{alloc}, map[string]EpicRef{"K-1": {Key: "E-1", Name: "Epic", Accounting: "CapEx"}})

	col := columnIndex(rows[0])
	assert.Equal(t, "CapEx", rows[1][col["epic accounting"]])
	assert.Equal(t, "no", rows[1][col["operator placeholder"]])
	assert.Equal(t, "", rows[2][col["epic accounting"]], "no epic, no accounting")
	assert.Equal(t, "yes", rows[2][col["operator placeholder"]], "title matches ignoring case and spaces")
}
