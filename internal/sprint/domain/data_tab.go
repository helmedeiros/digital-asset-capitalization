package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// DataTabName is the flat, one-row-per-issue tab meant to feed pivots, charts
// and formulas in a spreadsheet.
const DataTabName = "Data"

const (
	noEpic       = "(no epic)"
	capEx        = "CapEx"
	opEx         = "OpEx"
	unclassified = "Unclassified"
	yes          = "yes"
	no           = "no"
)

// DataTabHeader is the column layout of the Data tab. Every column is a plain
// value (no merged or title rows), so appending sprints keeps it a clean table.
var DataTabHeader = []string{
	"sprint", "sprint start", "month", "quarter", "final",
	"issueKey", "issueType", "issueTitle", "epicKey", "epic",
	"workType", "capex/opex", "asset", "status", "person-sprints",
	"dateStarted", "dateCompleted", "in sprint window", "wont do",
	"epic accounting", "operator placeholder",
}

// EpicRef is the epic an issue belongs to.
type EpicRef struct {
	Key  string
	Name string
	// Accounting is the epic's IAS38 label read as CapEx or OpEx; empty when
	// the epic carries neither
	Accounting string
}

// operatorPlaceholder is the title of the standing ticket that logs the
// operator rotation; the work itself is tracked on its own tickets.
const operatorPlaceholder = "operator"

// BuildDataTab flattens the sprint allocations into one row per issue per
// sprint. person-sprints is the effort of the issue (1.0 is one person for one
// whole sprint); capex/opex follows the IAS38 mapping where development is
// CapEx and maintenance and discovery are OpEx; final is "no" while the sprint
// is still running, so reports can leave unfinished allocations out. "in sprint
// window" is "no" for work that finished before the sprint started or began
// after it ended (the allocation still gives such tickets hours), and "wont do"
// marks tickets closed without being done, so reports can leave either out.
// "epic accounting" is the epic's IAS38 label, which lets a report treat
// discovery inside a CapEx epic as CapEx. The standing Operator ticket is left
// out, because its time is already on the tickets it covers; the "operator
// placeholder" column stays (always "no") so existing sheets keep their layout.
func BuildDataTab(allocs []SprintAllocation, epics map[string]EpicRef) [][]string {
	sorted := append([]SprintAllocation(nil), allocs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start.Before(sorted[j].Start) })

	rows := [][]string{DataTabHeader}
	for _, alloc := range sorted {
		if len(alloc.Rows) < 2 {
			continue
		}
		col := columnIndex(alloc.Rows[0])
		people := personColumns(alloc.Rows[0], col)
		final := yes
		if alloc.Active {
			final = no
		}
		for _, row := range alloc.Rows[1:] {
			if isOperatorPlaceholder(cell(row, col["issueTitle"])) {
				continue
			}
			var effort float64
			for _, p := range people {
				effort += percent(cell(row, p.index))
			}
			asset := cell(row, col["assetName"])
			if asset == "" {
				asset = unassignedAsset
			}
			key := IssueKey(cell(row, col["issueKey"]))
			epic := epics[key]
			epicName := epic.Name
			if epicName == "" {
				epicName = epic.Key
			}
			if epicName == "" {
				epicName = noEpic
			}
			sprint := cell(row, col["sprint"])
			if sprint == "" {
				sprint = alloc.Name
			}
			wt := cell(row, col["workType"])
			started, completed, status := cell(row, col["dateStarted"]), cell(row, col["dateCompleted"]), cell(row, col["status"])
			rows = append(rows, []string{
				sprint, alloc.Start.Format(dateLayout), alloc.Start.Format("2006-01"),
				fmt.Sprintf("%d-Q%d", alloc.Start.Year(), (int(alloc.Start.Month())-1)/3+1), final,
				key, cell(row, col["issueType"]), cell(row, col["issueTitle"]), epic.Key, epicName,
				wt, accounting(wt), asset, status, strconv.FormatFloat(effort, 'f', -1, 64),
				started, completed, inSprintWindow(alloc, started, completed), yesNo(isWontDo(status)),
				epic.Accounting, no,
			})
		}
	}
	return rows
}

// isOperatorPlaceholder recognises the standing Operator ticket by its title,
// ignoring case and surrounding spaces.
func isOperatorPlaceholder(title string) bool {
	return strings.EqualFold(strings.TrimSpace(title), operatorPlaceholder)
}

// accounting maps a work type onto the IAS38 split.
func accounting(workType string) string {
	switch workType {
	case workTypeDev:
		return capEx
	case workTypeMaint, workTypeDisc:
		return opEx
	default:
		return unclassified
	}
}

// IssueKey reads an issue key from an allocation row. The CSV writes keys as
// ="KEY" so Excel keeps them as text; the guard is dropped here.
func IssueKey(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, `="`) && strings.HasSuffix(s, `"`) {
		return s[2 : len(s)-1]
	}
	return s
}

// inSprintWindow is "no" when the ticket finished before the sprint started or
// started after it ended; tickets without dates are given the benefit of the doubt.
func inSprintWindow(alloc SprintAllocation, started, completed string) string {
	if completed != "" && completed < alloc.Start.Format(dateLayout) {
		return no
	}
	if !alloc.End.IsZero() && started != "" && started > alloc.End.Format(dateLayout) {
		return no
	}
	return yes
}

// isWontDo recognises the "Won't Do" status however it is spelled.
func isWontDo(status string) bool {
	var letters strings.Builder
	for _, r := range strings.ToLower(status) {
		if r >= 'a' && r <= 'z' {
			letters.WriteRune(r)
		}
	}
	return letters.String() == "wontdo"
}

func yesNo(b bool) string {
	if b {
		return yes
	}
	return no
}
