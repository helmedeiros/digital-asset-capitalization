---
name: sprint-refresh
description: Refresh the PRITEC CapEx/OpEx Google Sheet after a sprint closes. Use when the user says "export CW49", "refresh the sheet", "new sprint data", or asks for the current CapEx vs OpEx status. Exports the sprint, replaces its rows in the Sheet's Data tab, and reports the metrics.
---

# Sprint refresh (PRITEC CapEx vs OpEx Sheet)

Sheet: https://docs.google.com/spreadsheets/d/13sZPpVDBVOnIMZLKplBrc1Im0c1BpOvO5kFpv-XcGiA/edit
(Summary, By sprint, By quarter, Data). Everything is formulas over `Data`; never edit the other tabs' tables.

## Steps

1. Classify first if the sprint is not classified/locked (see the classification flow in the repo docs):
   `./assetcap tasks classify --project PRITEC --sprint "PRITEC 2026/CWnn" --platform jira --dry-run`, verify, then `--apply`.
2. Export only that sprint (about 10s, not the whole year):
   `make build && ./assetcap sprint export --project PRITEC --period 2026 --sprints CWnn --output <scratchpad>/alloc-CWnn.xlsx`
   The `Data` tab has columns A:U. `epic accounting` (T) is the epic's IAS38 label read from Jira, `operator placeholder` (U) is always "no" now: the export leaves the "Operator" ticket out.
3. Replace that sprint's rows in the Sheet `Data` tab:
   - `get_values Data!A:A`, find the rows whose sprint name equals the exported sprint, delete them (`deleteDimension` on Data, sheetId 241975304), then `append_values Data!A1` with the exported rows A:U (no header).
   - Do not touch columns V:W (helpers: sprint start as date, reported capex/opex).
   - If the sprint was the "active" one before, its `final` was `no`; re-export it and replace its rows too, and flip the earlier sprint to final the same way.
4. Read back and report: `Summary!A8:B12`, `Summary!H7:L11` (comparison), `By sprint` (new sprint's row), `By quarter` (current quarter). Check no `#REF!`/`#ERROR!`, and `Data` row count matches.
5. Tell the user: CapEx share of the new sprint, the quarter so far, the 3-month window, biggest epics/assets, and anything unusual (unclassified issues, `(no epic)`, new assets beyond the 11-12 series the asset-mix charts cover).

## Reporting rules (agreed with the user)

- Toggles at `Summary!I3:I6` default to yes: leave out "Operator" placeholder tickets, tickets finished outside their sprint, Won't Do tickets, and count discovery inside a CapEx epic as CapEx. Discovery in an OpEx epic stays OpEx.
- Operational-labelled tickets are OpEx; spikes/documentation/discovery are OpEx unless the epic is CapEx.
- Say which toggles are active when quoting a ratio.
