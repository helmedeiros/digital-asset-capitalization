package usecase

import (
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/helmedeiros/digital-asset-capitalization/internal/sprint/domain"
	"github.com/helmedeiros/digital-asset-capitalization/internal/sprint/domain/ports"
)

// sprintAllocator is what the export needs from the sprint service.
type sprintAllocator interface {
	ListSprints(project, period string) (*ListSprintsResult, error)
	ProcessJiraIssuesWithOptions(project, sprint, override string, useSprintBoundedCalculation bool, opts ...SprintAllocationOption) (string, error)
}

// ExportAllocationsInput selects the sprints and the workbook layout.
type ExportAllocationsInput struct {
	Project  string
	Period   string // e.g. "Q4 2026" or "2026"
	Grouping domain.TabGrouping
	Output   string
	// Sprints, when set, limits the export to sprints whose name contains one
	// of these (e.g. "CW49"), so a refresh does not re-read the whole period
	Sprints []string
	// Options are passed to every sprint's allocation (work streams, hours, exclusions)
	Options []SprintAllocationOption
}

// ExportAllocationsResult summarises what was written.
type ExportAllocationsResult struct {
	Sprints []string
	Tabs    []string
}

// ExportAllocationsUseCase writes the allocation of every sprint of a period
// into one workbook.
type ExportAllocationsUseCase struct {
	sprints sprintAllocator
	writer  ports.WorkbookWriter
	epics   ports.EpicResolver
}

// NewExportAllocationsUseCase creates the use case.
func NewExportAllocationsUseCase(sprints sprintAllocator, writer ports.WorkbookWriter) *ExportAllocationsUseCase {
	return &ExportAllocationsUseCase{sprints: sprints, writer: writer}
}

// WithEpicResolver makes the Data tab carry each issue's epic; without it the
// epic columns stay empty.
func (u *ExportAllocationsUseCase) WithEpicResolver(epics ports.EpicResolver) *ExportAllocationsUseCase {
	u.epics = epics
	return u
}

// Execute allocates each sprint that starts inside the period (sprint-bounded,
// like `sprint allocate --sprint-bounded`), groups them into tabs by start date
// and writes the workbook.
func (u *ExportAllocationsUseCase) Execute(in ExportAllocationsInput) (*ExportAllocationsResult, error) {
	if in.Output == "" {
		return nil, fmt.Errorf("output file is required")
	}
	listed, err := u.sprints.ListSprints(in.Project, in.Period)
	if err != nil {
		return nil, err
	}
	periodStart, periodEnd, err := NewListSprintsUseCase(nil).parsePeriod(in.Period)
	if err != nil {
		return nil, fmt.Errorf("invalid period format: %w", err)
	}

	var allocs []domain.SprintAllocation
	var names []string
	for _, sprint := range listed.Sprints {
		start, err := time.Parse(time.RFC3339, sprint.StartDate)
		if err != nil || !startsWithin(start, periodStart, periodEnd) || !wantedSprint(sprint.Name, in.Sprints) {
			continue
		}
		out, err := u.sprints.ProcessJiraIssuesWithOptions(in.Project, sprint.Name, "", true, in.Options...)
		if err != nil {
			return nil, fmt.Errorf("failed to allocate %s: %w", sprint.Name, err)
		}
		rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
		if err != nil {
			return nil, fmt.Errorf("failed to read allocation of %s: %w", sprint.Name, err)
		}
		end, _ := time.Parse(time.RFC3339, sprint.EndDate)
		allocs = append(allocs, domain.SprintAllocation{Name: sprintTitle(sprint), Start: start, End: end, Rows: rows, Active: !strings.EqualFold(sprint.State, "closed")})
		names = append(names, sprint.Name)
	}
	if len(allocs) == 0 {
		return nil, fmt.Errorf("no sprints of project %s start in %s", in.Project, in.Period)
	}

	epics, err := u.resolveEpics(allocs)
	if err != nil {
		return nil, err
	}

	tabs := domain.BuildWorkbook(allocs, in.Grouping)
	tabs = append([]domain.SheetTab{
		{Name: domain.AssetSummaryTab, Rows: domain.BuildAssetSummary(allocs, time.Now())},
		{Name: domain.DataTabName, Rows: domain.BuildDataTab(allocs, epics)},
	}, tabs...)
	if err := u.writer.Write(in.Output, tabs); err != nil {
		return nil, err
	}
	result := &ExportAllocationsResult{Sprints: names}
	for _, tab := range tabs {
		result.Tabs = append(result.Tabs, tab.Name)
	}
	return result, nil
}

// resolveEpics looks up the epic of every exported issue, when a resolver is set.
func (u *ExportAllocationsUseCase) resolveEpics(allocs []domain.SprintAllocation) (map[string]domain.EpicRef, error) {
	if u.epics == nil {
		return nil, nil
	}
	seen := map[string]bool{}
	var keys []string
	for _, alloc := range allocs {
		if len(alloc.Rows) < 2 {
			continue
		}
		keyCol := -1
		for i, h := range alloc.Rows[0] {
			if h == "issueKey" {
				keyCol = i
			}
		}
		if keyCol < 0 {
			continue
		}
		for _, row := range alloc.Rows[1:] {
			if keyCol >= len(row) {
				continue
			}
			if key := domain.IssueKey(row[keyCol]); key != "" && !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	epics, err := u.epics.ResolveEpics(keys)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve epics: %w", err)
	}
	return epics, nil
}

// wantedSprint is true when no filter is set or the name contains one of them.
func wantedSprint(name string, only []string) bool {
	if len(only) == 0 {
		return true
	}
	for _, o := range only {
		if o != "" && strings.Contains(strings.ToLower(name), strings.ToLower(o)) {
			return true
		}
	}
	return false
}

// startsWithin compares calendar days, so a sprint starting late on the last
// day of the period still belongs to it.
func startsWithin(start, from, to time.Time) bool {
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	return !day.Before(from) && !day.After(to)
}

// sprintTitle is the title row above a sprint's table; unfinished sprints are
// flagged because their allocation is not final.
func sprintTitle(sprint ports.Sprint) string {
	if state := strings.ToLower(sprint.State); state != "" && state != "closed" {
		return fmt.Sprintf("%s (%s)", sprint.Name, state)
	}
	return sprint.Name
}
