# Phase 6 report: Milestone C (browse, lineage tree, exports)

2026-12-01. Screenshots: `docs/screenshots/15…19-*.png`. Print sample:
`docs/print-sample-plasmodium-falciparum.pdf`.

## What was built

- **Seed list v3:** every entry stores its NCBI major-rank lineage. It was rebuilt live, with 145
  organisms, so the tree is drawn offline from verified data.
- **`internal/browse`:**
  - organisms by group;
  - organisms by curated list, sorted by tier, with publisher, year, citation and link, and the
    evidence page when the list names a disease;
  - the lineage tree as a trie keyed by taxon ID, with counts per node.

  Every count states its basis: organisms in the curated list, not all species.
- **Lineage tree view** (layout written from scratch):
  - a left-to-right dendrogram with collapsible nodes;
  - the ARIA tree keyboard pattern, zoom (buttons, Ctrl/⌘ + wheel) and drag-to-pan;
  - curated organisms highlighted and opening their profile;
  - a nested-list text fallback.
- **Exports** (profile header → Export):
  - **JSON:** the full profile with provenance, plus app version, time, licence notice and citation.
    Saved through the native dialog, `.json` only, max 5 MB.
  - **Print / Save as PDF:**
    - a print-only document with every tab, the treatment banner and the citation;
    - collapsed sections are opened and link URLs are printed;
    - `Window.Print()` then opens the OS print dialog. Wails v3 implements this on macOS natively
      and via `window.print()` on Windows and Linux.
  - **Copy citation:** organism and taxon ID, app version and date, each source with its licence and
    access date.
- **Five new bound methods:** `Browse`, `GetTree`, `GetCitation`, `ExportProfileJSON`, `PrintProfile`
  (18 in total, enforced by test).
- **Recents and favorites** were already built in Phase 4 (typed and corruption-safe).
- **Docs:** this report plus `ARCHITECTURE.md`, `SECURITY.md`, `TESTING.md`, `DECISIONS.md`, a
  `docs/README.md` index, and the Phase 2–5 reports, which until now existed only in chat.

## Results (all run locally on macOS, Apple M2)

| Check | Result |
|---|---|
| golangci-lint, gofmt, go vet | ran and passed (0 issues after 2 fixes) |
| `go test -race ./...` (20 packages) | ran and passed |
| Coverage across internal packages (statement-weighted) | 85.5% |
| govulncheck | no vulnerabilities |
| tsc strict, ESLint, Prettier | ran and passed |
| Vitest 68/68 | ran and passed. New: tree layout property tests (no overlap, parent between children, x = depth, determinism); browse/tree data contract; print document contains every section and the banner for all 19 profiles |
| Playwright 55/55 (headless) | ran and passed. New flows: browse by group and list; tree keyboard and list fallback; export menu (JSON, print, citation). New screenshots 15–18 in light and dark |
| Print layout → PDF (Chromium) | ran and passed: 7 pages with all five sections, treatment banner, MedlinePlus credit, genome size and citation |
| Real app (macOS) | rebuilt, launched hidden, frontend connected, quit cleanly |

## Problems found and fixed

- **Home/End in the tree** jumped to the topmost-drawn node instead of the root. They now follow tree
  order, as the ARIA tree pattern specifies.
- **The Export menu** stayed open after choosing an item, so the next click closed it. It now closes
  on choose, and its items are proper `menuitem`s.
- **Print dropped collapsed content.** `<details>` sections can't be opened by CSS for print, so the
  print builder opens them.
- **Tree root label overlapped the connector lines.** Shortened to "Curated list".
- **Playwright type setup:** the tests moved to the Node tsconfig, because `page.pdf()` returns a
  Node `Buffer`.
- **Lint:** an `EqualFold` style fix, and a gosec path warning in the dev-only `uidata` tool, now
  guarded by a fixed file-name allowlist.

## Not verified

- The **native print dialog and "Save as PDF"** were not driven. The layout was verified with
  Chromium's PDF engine, not WebKit.
- The **native save dialog** for JSON and CSV is stubbed in Go tests.
- Windows and Linux were not tested; that comes with CI in Phase 8.
