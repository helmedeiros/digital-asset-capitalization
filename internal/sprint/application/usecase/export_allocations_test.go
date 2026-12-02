package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/helmedeiros/digital-asset-capitalization/internal/sprint/domain"
	"github.com/helmedeiros/digital-asset-capitalization/internal/sprint/domain/ports"
)

const (
	testSprintStart = "2026-10-13T09:00:00Z"
	testSprintEnd   = "2026-11-03T09:00:00Z"
	testPeriod      = "Q4 2026"
	testIssue       = "A-1"
)

type fakeAllocator struct {
	sprints []ports.Sprint
	csv     map[string]string
	called  []string
}

func (f *fakeAllocator) ListSprints(string, string) (*ListSprintsResult, error) {
	return &ListSprintsResult{Sprints: f.sprints}, nil
}

func (f *fakeAllocator) ProcessJiraIssuesWithOptions(_, sprint, _ string, bounded bool, _ ...SprintAllocationOption) (string, error) {
	if !bounded {
		return "", assert.AnError
	}
	f.called = append(f.called, sprint)
	return f.csv[sprint], nil
}

type captureWriter struct {
	path string
	tabs []domain.SheetTab
}

func (c *captureWriter) Write(path string, tabs []domain.SheetTab) error {
	c.path, c.tabs = path, tabs
	return nil
}

func TestExportAllocations(t *testing.T) {
	t.Parallel()

	alloc := &fakeAllocator{
		sprints: []ports.Sprint{
			// overlaps Q4 but started in September: belongs to Q3, not exported
			{Name: "S0", State: "closed", StartDate: "2026-09-29T09:00:00Z", EndDate: testSprintStart},
			{Name: "S1", State: "closed", StartDate: testSprintStart, EndDate: testSprintEnd},
			{Name: "S2", State: "active", StartDate: testSprintEnd, EndDate: "2026-11-17T09:00:00Z"},
		},
		csv: map[string]string{"S1": "issueKey,status\nA-1,Done\n", "S2": "issueKey,status\nA-2,Done\n"},
	}
	w := &captureWriter{}

	res, err := NewExportAllocationsUseCase(alloc, w).Execute(ExportAllocationsInput{
		Project: "A", Period: testPeriod, Grouping: domain.GroupByQuarter, Output: "out.xlsx",
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"S1", "S2"}, alloc.called)
	assert.Equal(t, []string{"Assets", "Data", "2026-Q4"}, res.Tabs)
	assert.Equal(t, "out.xlsx", w.path)
	require.Len(t, w.tabs, 3)
	assert.Equal(t, "Assets", w.tabs[0].Name)
	assert.Equal(t, "Data", w.tabs[1].Name)
	assert.Equal(t, [][]string{
		{"S1"}, {"issueKey", "status"}, {"A-1", "Done"},
		{}, {},
		{"S2 (active)"}, {"issueKey", "status"}, {"A-2", "Done"},
	}, w.tabs[2].Rows)
}

func TestExportAllocations_Errors(t *testing.T) {
	t.Parallel()

	uc := NewExportAllocationsUseCase(&fakeAllocator{}, &captureWriter{})

	_, err := uc.Execute(ExportAllocationsInput{Project: "A", Period: "2026"})
	assert.Error(t, err, "output required")

	_, err = uc.Execute(ExportAllocationsInput{Project: "A", Period: "2026", Output: "x.xlsx"})
	assert.ErrorContains(t, err, "no sprints", "nothing starts in the period")

	_, err = uc.Execute(ExportAllocationsInput{Project: "A", Period: "someday", Output: "x.xlsx"})
	assert.Error(t, err, "bad period")
}

type fakeEpics struct {
	epics map[string]domain.EpicRef
	err   error
	asked []string
}

func (f *fakeEpics) ResolveEpics(keys []string) (map[string]domain.EpicRef, error) {
	f.asked = keys
	return f.epics, f.err
}

func TestExportAllocations_DataTabCarriesEpics(t *testing.T) {
	t.Parallel()

	alloc := &fakeAllocator{
		sprints: []ports.Sprint{{Name: "S1", State: "closed", StartDate: testSprintStart, EndDate: testSprintEnd}},
		csv:     map[string]string{"S1": "sprint,issueKey,workType,assetName,Ann\nS1,A-1,cap-development,cap-asset-x,100.00%\nS1,A-2,cap-maintenance,,50.00%\n"},
	}
	epics := &fakeEpics{epics: map[string]domain.EpicRef{testIssue: {Key: "E-9", Name: "Big epic"}}}
	w := &captureWriter{}

	_, err := NewExportAllocationsUseCase(alloc, w).WithEpicResolver(epics).Execute(ExportAllocationsInput{
		Project: "A", Period: testPeriod, Grouping: domain.GroupByQuarter, Output: "out.xlsx",
	})

	require.NoError(t, err)
	assert.Equal(t, []string{testIssue, "A-2"}, epics.asked, "each issue is looked up once")
	var data []domain.SheetTab
	for _, tab := range w.tabs {
		if tab.Name == domain.DataTabName {
			data = append(data, tab)
		}
	}
	require.Len(t, data, 1)
	col := map[string]int{}
	for i, h := range data[0].Rows[0] {
		col[h] = i
	}
	assert.Equal(t, "Big epic", data[0].Rows[1][col["epic"]])
	assert.Equal(t, "CapEx", data[0].Rows[1][col["capex/opex"]])
	assert.Equal(t, "(no epic)", data[0].Rows[2][col["epic"]])
}

func TestExportAllocations_EpicLookupFailureStopsTheExport(t *testing.T) {
	t.Parallel()

	alloc := &fakeAllocator{
		sprints: []ports.Sprint{{Name: "S1", State: "closed", StartDate: testSprintStart, EndDate: testSprintEnd}},
		csv:     map[string]string{"S1": "issueKey,status\nA-1,Done\n"},
	}
	w := &captureWriter{}

	_, err := NewExportAllocationsUseCase(alloc, w).WithEpicResolver(&fakeEpics{err: assert.AnError}).Execute(ExportAllocationsInput{
		Project: "A", Period: testPeriod, Grouping: domain.GroupByQuarter, Output: "out.xlsx",
	})

	assert.ErrorContains(t, err, "resolve epics")
	assert.Empty(t, w.path, "nothing is written when epics cannot be resolved")
}

func TestExportAllocations_EpicLookupUsesPlainIssueKeys(t *testing.T) {
	t.Parallel()

	alloc := &fakeAllocator{
		sprints: []ports.Sprint{{Name: "S1", State: "closed", StartDate: testSprintStart, EndDate: testSprintEnd}},
		csv:     map[string]string{"S1": "sprint,issueKey,workType,assetName,Ann\nS1,\"=\"\"A-1\"\"\",cap-development,,100.00%\nS1,\"=\"\"A-1\"\"\",cap-development,,0.00%\n"},
	}
	epics := &fakeEpics{}

	_, err := NewExportAllocationsUseCase(alloc, &captureWriter{}).WithEpicResolver(epics).Execute(ExportAllocationsInput{
		Project: "A", Period: testPeriod, Grouping: domain.GroupByQuarter, Output: "out.xlsx",
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"A-1"}, epics.asked, "guard stripped, duplicates folded")
}

func TestExportAllocations_SprintsFilterLimitsTheExport(t *testing.T) {
	t.Parallel()

	alloc := &fakeAllocator{
		sprints: []ports.Sprint{
			{Name: "P 2026/CW41", State: "closed", StartDate: testSprintStart, EndDate: testSprintEnd},
			{Name: "P 2026/CW43 (x)", State: "closed", StartDate: testSprintEnd, EndDate: "2026-11-17T09:00:00Z"},
		},
		csv: map[string]string{"P 2026/CW41": "issueKey\nA-1\n", "P 2026/CW43 (x)": "issueKey\nA-2\n"},
	}

	_, err := NewExportAllocationsUseCase(alloc, &captureWriter{}).Execute(ExportAllocationsInput{
		Project: "A", Period: testPeriod, Grouping: domain.GroupByQuarter, Output: "out.xlsx", Sprints: []string{"cw43"},
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"P 2026/CW43 (x)"}, alloc.called, "only the matching sprint is allocated")
}
