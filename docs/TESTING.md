# Testing

**Rule of thumb:** automated tests never touch the live internet. They replay real API responses
recorded once (the "fixtures"). Live checks are separate, manual, and say so.

## How to run

| What | Command | Network? |
|---|---|---|
| Go tests with race detector | `wails3 task test` (or `go test -race ./...`) | no (fixtures) |
| Lint everything | `wails3 task lint` | no |
| TypeScript strict check | `wails3 task typecheck` | no |
| Frontend unit tests (Vitest) | `cd frontend && npm test` | no |
| UI flows (Playwright, headless) | `cd frontend && npm run e2e` | no (test double) |
| Screenshots (light and dark) | `cd frontend && npm run screenshots` | no |
| Re-record fixtures | `wails3 task fixtures` | **live** |
| Live smoke test: one request per host, then every test organism cold and warm, per-source PASS/FAIL, schema drift, treatment audit | `wails3 task smoke` | **live** |
| Gather the built-in data (about 25 min) | `go run ./tools/builddata` | **live** |
| Spot-check the shipped data against independent sources | `go run ./tools/spotcheck -builtin` | **live** |
| Rebuild the curated seed list | `go run ./tools/buildseed` | **live** |
| Fact spot-check vs independent sources (E-utilities, genome FASTA, Wikidata API) | `go run ./tools/spotcheck` | **live** |
| Export UI test data from fixtures | `go run ./tools/uidata` | no |

On macOS, the Taskfile sets `MACOSX_DEPLOYMENT_TARGET=13.0` for plain `go` commands so the linker
matches the Wails build.

## Continuous integration (GitHub Actions)

- **`ci.yml`** runs on every pull request and every push to `main`. It never uses the live network.
  - Lint: golangci-lint, gofmt, go vet, govulncheck, tsc strict, ESLint and Prettier.
  - Tests: `go test -race` and Vitest on Ubuntu 24.04, Windows Server 2025 and macOS 15.
  - Playwright flows in headless Chromium on Ubuntu.
  - A production `wails3 build` on all three OSes.
- **`release.yml`** runs when you push a `v*` tag, or by hand as a dry run that only builds the
  packages.
  - It checks that the tag version matches `build/config.yml` and `frontend/package.json`.
  - It tests, then packages for each OS, and attaches the packages plus `SHA256SUMS` to the tag's
    GitHub Release.

If Playwright's own browser isn't installed, `PW_CHANNEL=chrome npm run e2e` uses an installed
Google Chrome, headless.

## Coverage

`go test -coverpkg=./internal/... ./internal/...` counts every test against every internal package:
**86.4%** (2026-12-01). A plain `go test -cover` reports each package's own tests only, which is
lower for packages exercised mainly from elsewhere (`merge` 80.6% alone, `resolve` has no test file
of its own and is covered by the search, profile and app tests).

## The fixture pipeline

```
live APIs ──(tools/recordfixtures runs the REAL resolver + profile builder)──► testdata/fixtures/api/*.json
                                                                                     │
          Go tests ◄── testfix.Replayer (a sources.Getter) ◄─────────────────────────┤
                                                                                     │
  tools/uidata builds profiles/searches/comparisons/browse/tree from the fixtures ───┘──► frontend/tests/data/*.json
                                                                                     │
          Vitest + Playwright ◄── tests/fixtureBackend.ts (validates every file with the production zod schemas)
```

- Each fixture stores its URL, method, request body, time and status, and `live: true`. Recorded
  failures (404s) replay as the same typed errors.
- The replayer fails loudly on any request without a fixture, so a test can never quietly reach the
  network.
- `TestFixtureAgeReport` logs how old the fixtures are. Re-record when sources change.

## What each layer proves

| Layer | Examples |
|---|---|
| Go unit tests | netlayer (allowlist, dedupe, cancellation, priority, rate limit, Retry-After, size cap, redirects); cache (integrity, LRU, corruption, per-organism tags, shared entries kept on delete); search (ranking, typos, diacritics); merge (conflicts, genus-level labels, coverage counts); safety filters; SPARQL injection; CSV formula guard |
| Go property tests (`rapid`) | normalization idempotent; exact match always first; ranking independent of input order; edit-distance laws; backoff bounds; cache-key uniqueness |
| Go contract tests | every fixture parses; broken copies are rejected as schema drift; unknown fields ignored |
| Go integration (fixtures) | all 19 test organisms build with full provenance; dashboard sizes, merged-ID tags, folder edits and offline Refresh through the bound methods; library v1 → v2 upgrade, folder nesting/cycle/delete rules; resolver cases (renamed, merged, deleted, ambiguous); offline reload from cache with 0 network calls; bound-method allowlist |
| Vitest | Go→zod contract for every exported profile; **treatment audit for every organism**; group-specific fields; tree layout property tests; print document completeness; router round-trips; palette colorblind and contrast checks |
| Playwright | every header button reachable by clicking; dashboard: save on open, folders by menu and drag and drop, breadcrumb, move rules, both delete modes, Refresh online and offline; search → disambiguation → profile; tabs and keyboard; per-section retry; offline; rate limit; deleted and merged IDs; sources drawer; compare and CSV; browse; tree keyboard; export menu; print layout rendered to PDF |

## What is NOT covered automatically

- **The native window itself.** No WebDriver-style driver exists for Wails web views. Playwright
  drives the same UI in headless Chromium against the test double instead. The real app is checked
  by building it, launching it hidden, and confirming the frontend runtime connects.
- **The native print and save dialogs.** Go tests stub them. The print layout is rendered to PDF by
  Chromium, not by WebKit or WebView2.
- **Windows and Linux.** Go and Vitest tests plus a production build run in CI on both. The app
  window itself has not been opened on either OS: **UNTESTED LOCALLY, verified only by CI**.
- **Live API behavior over time.** Only the manual smoke test and re-recording check it.
