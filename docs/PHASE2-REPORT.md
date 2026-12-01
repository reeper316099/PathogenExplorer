# Phase 2 report: scaffold, security shell, network layer

Commits `b3cf84e` and `763b4ef` (2026-11-30). Machine: macOS 27, Apple M2.

## What was built

- **Wails v3.1.0 project.** It uses `Taskfile.yml` and `build/config.yml`; v3 has no `wails.json`.
  App metadata is set (`io.github.pathogenexplorer`).
- **`internal/netlayer`:**
  - checks before sending: exact-host https allowlist, GET (POST only for Wikidata), header
    allowlist, no credentials in URLs;
  - per-host token buckets below published limits, and user requests before prefetches;
  - in-flight dedupe with reference-counted cancellation;
  - full-jitter backoff that honors Retry-After host-wide;
  - size caps, re-validated redirects, and typed errors.
- **`internal/cache`:** atomic writes, SHA-256 integrity check on every read, LRU cap, recovery from
  corrupt entries, stats.
- **`internal/fetch`:** per-source TTLs, stale-while-offline, and forced offline mode.
- **`internal/opener`:** link allowlist. **`internal/settings`:** corruption-safe theme and window
  geometry.
- **Frontend:**
  - strict TypeScript and zod-validated bindings;
  - the `Backend` interface with a test double, and a CSP injected at build time;
  - shell, status bar and menu commands.
- **Taskfile scripts:** `typecheck`, `lint`, `format`, `test`, `fixtures`, `smoke`.

## Results (all run locally)

| Check | Result |
|---|---|
| `go test -race` | ran and passed. Coverage: netlayer 84.8%, cache 83.2%, fetch 89.3%, opener 95.2%, settings 83.6% |
| golangci-lint v2.15.0, gofmt, go vet | ran and passed (0 issues after fixing 13 findings) |
| govulncheck | ran: no vulnerabilities |
| tsc, ESLint, Prettier, Vitest (10 tests) | ran and passed |
| Live smoke test (**live network**) | 7/7 PASS. NCBI 446 ms, Wikidata 338 ms, Wikipedia 136 ms, MedlinePlus 326 ms, BacDive 598 ms; non-allowlisted host and plain http refused |
| `wails3 build` + `.app` | ran and passed (47 s, 12 MB) |
| App launch (hidden) | frontend runtime connected under CSP, quit cleanly, window size restored exactly on relaunch |

## Problems found and fixed

- **Window grew 31 px per launch.** `Size()` includes the title bar, so the difference is now measured
  once and subtracted.
- **Quitting skipped the close hook.** Geometry is now saved on move/resize (debounced).
- **Go compiled npm code.** A Go package inside `frontend/node_modules` was being compiled by `go vet`.
  `frontend/` is now its own Go module, and the frontend builds to `ui/dist`.
- **Template leftovers removed:** a build task that downloaded remote CSS, and placeholder app names.
- **Dependency pins:** jsdom pinned to 29.1.1 (jsdom 31 needs a newer Node), and `@types/node` added
  for the Vite config only.

## Not verified in this phase

The window was never looked at directly (it was only launched hidden). Windows and Linux were not
tested.
