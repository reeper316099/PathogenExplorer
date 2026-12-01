# Phase 4 report: Milestone A UI (taxonomy and genome profile)

Commit `1c5c67a` (2026-12-01). Screenshots: `docs/screenshots/01…10-{light,dark}.png`.

## What was built

- **Bound methods:**
  - `Search` and `GetProfile`: context-cancellable, returning a typed `APIError`;
  - Recents and Favorites (`internal/library`), with the seed list embedded.
- **Frontend:**
  - zod mirror of the whole profile, and a hash router with back/forward;
  - search with category and example chips, grouped results, "Why this order?" and disambiguation;
  - profile header with taxon chip, favorite star, coverage ring + table, and Sources button;
  - Overview and Genome tabs, the sources drawer, and an About/Limitations page;
  - per-section retry, skeletons, and keyboard navigation.
- **Palette check:** a test simulates color-vision deficiencies (Machado et al. 2009) and checks WCAG
  contrast.

## Results

| Check | Result |
|---|---|
| Go: lint, gofmt, `go test -race` (17 packages) | ran and passed |
| Bound-method allowlist test | ran and passed |
| Offline reload of a viewed organism | ran and passed: second load from cache with 0 network calls; unseen organism → `network_down` |
| tsc, ESLint, Prettier, Vitest 18/18 | ran and passed (incl. all 19 Go-built profiles validating against zod) |
| Playwright, 10 flows + 20 screenshots (headless, test double) | ran and passed |
| Colorblind check | min ΔE: normal 33.4, protanopia 22.7, deuteranopia 17.9, tritanopia 17.0 (threshold 10) |
| Contrast | all text pairs ≥ 4.5:1 in both themes, after the fix below |
| Real app (macOS) | launched hidden, frontend connected under CSP, quit cleanly |

## Problems found and fixed

- **Header contrast:** white text on #22A06B is 3.33:1. The header gradient's end is now #1b7e54
  (same hue).
- **Missing list for SARS-CoV-2:** it showed no curated list because its WHO entry names the
  subgenus *Sarbecovirus*. Ancestor matching now walks NCBI's full parent chain.
- **Unlabeled derived value:** the GC% "derived" badge was missing.
- **Drawer scroll:** the sources drawer opened scrolled to the bottom.

## Not verified

The real window was not clicked through, and Windows and Linux were not tested.
