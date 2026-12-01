# Phase 5 report: Milestone B UI (biology, disease, treatment, compare)

Commit `78e5767` (2026-12-01). Screenshots: `docs/screenshots/11…14-{light,dark}.png`.

## What was built

- **`internal/compare`:**
  - field-by-field statuses: same, different, missing in A/B/both, not comparable;
  - warnings when ranks or groups differ, plus the honesty banner;
  - CSV with a metadata header row and a formula-injection guard.
- **New bound methods:** `Compare` and `ExportComparisonCSV`. Saving uses the native dialog, `.csv`
  only, with a 5 MB cap; a cancelled dialog writes nothing.
- **Biology tab:** group-specific fields only, with conflicts shown inline.
- **Disease & Spread tab:** each disease with its MedlinePlus page and attribution. Regions are shown
  honestly as not available, with CDC link-outs.
- **Treatment & Prevention tab:**
  - the standing banner comes first;
  - verbatim, attributed summaries, or "No verified summary in our sources";
  - link-outs, and crowd-sourced vaccines labeled as such.
- **Compare view:** pickers, status icons plus words, export and swap. **Sources drawer:** grouped by
  source.

## Results

| Check | Result |
|---|---|
| Go: lint, gofmt, `go test -race` (18 packages) | ran and passed |
| Vitest 60/60 | ran and passed, incl. a **treatment audit of all 19 organisms**: banner first, attributed and dated summaries, no digits or regimen text, honest fallback |
| Playwright, 13 flows + 30 screenshots | ran and passed |
| Real app (macOS) | rebuilt, launched hidden, connected, quit cleanly |

## Findings

- **Treatment summaries are rare.** Only *S. aureus* has any (2). The MedlinePlus link depends on
  ICD-10-CM codes on Wikidata disease items, and most items lack them.
- **SNOMED CT measured and skipped.** It would add 1 of 48 diseases and 0 organisms, and TB has
  neither code (decision 16 in `DECISIONS.md`).
- **Fixed:**
  - compare pickers showed "Taxon N" for organisms not in recents;
  - status icons now use high-contrast text with a colored border.
