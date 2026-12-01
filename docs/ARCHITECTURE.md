# Architecture

PathogenExplorer is a desktop app built with **Go + Wails v3**. The Go backend does all data work.
The TypeScript frontend runs inside the operating system's own web view (WebKit on macOS, WebView2
on Windows, WebKitGTK on Linux). There is no server and no web version.

## The big picture

```
┌──────────────────────────── Desktop window (OS web view) ─────────────────────────────┐
│  TypeScript UI (frontend/src)                                                           │
│  router · search · profile tabs · compare · browse/tree · exports                       │
│  every value from Go is re-checked with zod (api/schemas.ts)                            │
└───────────────┬────────────────────────────────────────────────────────────────────────┘
                │ generated, typed bindings (frontend/bindings) — 21 methods, nothing else
┌───────────────▼────────────────────────────────────────────────────────────────────────┐
│  AppService (app.go) — the ONLY bound type. Validates every argument, returns typed      │
│  APIError {kind, message, retryAfterSec}. Context-cancellable calls.                     │
├────────────────────────────────────────────────────────────────────────────────────────┤
│  resolve      → name / ID → candidates (never a silent first hit)                        │
│  profile      → loads every section concurrently, records per-section failures           │
│  merge        → one profile: provenance on every value, conflicts, rank labels, coverage │
│  compare · browse · export · search (from-scratch fuzzy ranking) · seed (curated list)   │
├────────────────────────────────────────────────────────────────────────────────────────┤
│  sources/*    ncbitax · ncbigenome · wikidata · wikipedia · medlineplus · bacdive         │
│               typed decoding, required-field checks, schema drift → diag log             │
├────────────────────────────────────────────────────────────────────────────────────────┤
│  fetch        cache first → network → stale cache when offline (labeled)                 │
│  cache        disk, SHA-256 integrity, LRU 200 MB, per-source TTL                        │
│  netlayer     https + exact-host allowlist, token buckets, priority, dedupe, retry,      │
│               Retry-After, size caps, typed errors — the ONLY code that touches network  │
└───────────────┬────────────────────────────────────────────────────────────────────────┘
                ▼
   api.ncbi.nlm.nih.gov · query.wikidata.org · en.wikipedia.org · connect.medlineplus.gov · api.bacdive.dsmz.de
```

## What happens when you open a profile

1. **Click.** The UI calls `GetProfile(562)` through the generated binding. The call returns a
   cancellable promise. If you navigate away, Wails cancels the Go `context`, and in-flight HTTP
   requests are aborted.
2. **Validate.** `AppService.GetProfile` turns the number into a `model.TaxonID` with
   `model.NewTaxonID`, which rejects 0, negatives and absurd values.
3. **Build** (`profile.Builder.Build`):
   - The NCBI taxonomy record comes first, because it's the identity. A merged ID becomes a note,
     and a missing ID returns `no_record`.
   - Four branches then run concurrently:
     - names, then BacDive (bacteria only; joined through the type strain);
     - genome assemblies and 4 level counts;
     - Wikidata organism facts, then the Wikipedia summary through the sitelink;
     - Wikidata diseases, then MedlinePlus through ICD-10-CM codes.
   - A branch that fails becomes a `SectionError`; the rest of the page still loads.
4. **Fetch.** Each request goes through `fetch.Fetcher.Get`:
   - a fresh cache hit returns immediately;
   - otherwise `netlayer` sends it, respecting that host's rate limit;
   - when offline, a stale cache entry is returned and labeled stale.
5. **Merge.** `merge.Profile` attaches provenance to every value and records conflicts. It labels
   values that are only known at a higher rank and computes coverage.
6. **Return.** The profile goes back as JSON. The frontend validates it with `ProfileSchema` and
   renders it with `textContent` only; `innerHTML` is banned by lint and by a test.

## Go packages

| Package | Responsibility | Talks to network? |
|---|---|---|
| `main` (main.go, app.go, assets.go) | Window, menu, wiring; `AppService` bound methods; embedded seed and frontend | no |
| `internal/netlayer` | Allowlist, rate limits, priority, dedupe, retry, size caps, typed errors | **yes (only here)** |
| `internal/cache` | Disk cache with integrity checks and LRU | no |
| `internal/fetch` | Cache-then-network policy, TTLs, offline mode | via netlayer |
| `internal/sources/*` | One client per data source: URLs, wire types, parsing, validation | via fetch |
| `internal/model` | `TaxonID`, `Sourced[T]`, `Provenance`, profile structs, coverage field list | no |
| `internal/resolve` | Query → candidates; merged/deleted IDs | via sources |
| `internal/profile` | Orchestrates one profile load concurrently | via sources |
| `internal/merge` | Combines sources into a profile (pure function) | no |
| `internal/search` | Normalization, edit distance, ranking (written from scratch) | no |
| `internal/seed` | Loads and validates the bundled curated list | no |
| `internal/browse` | Group/list views and the lineage tree from the seed | no |
| `internal/compare` | Field-by-field comparison and CSV | no |
| `internal/export` | JSON export and citation text | no |
| `internal/safety` | Treatment-text filters | no |
| `internal/opener` | Allowlist for links opened in the system browser | no |
| `internal/settings`, `internal/library` | Theme, window geometry; saved organisms (favorites, recents) and nested folders (corruption-safe files, v1 → v2 upgrade) | no |
| `internal/diag` | Local schema-drift log | no |
| `internal/testfix` | Fixture recording/replay for tests | recorder only |
| `tools/*` | `buildseed`, `recordfixtures`, `livesmoke`, `uidata` (developer tools, not shipped) | yes (live tools) |

## Frontend modules (`frontend/src`)

| Module | Responsibility |
|---|---|
| `api/backend.ts` | The `Backend` interface: everything the UI may ask of Go |
| `api/wailsBackend.ts` | Real implementation over the generated bindings; zod-validates replies |
| `api/schemas.ts` | zod mirror of the Go model (null slices become `[]`) |
| `api/errors.ts` | Reads Go's typed `APIError` from a rejected call |
| `router.ts` | Hash routes for home, search, taxon/tab, compare, browse and about; gives back/forward |
| `ui/shell.ts` | Top bar, rail, workspace, status bar, menu commands, keyboard shortcuts |
| `ui/searchView.ts`, `profileView.ts`, `*Tab.ts` | Search results, profile header and tabs |
| `ui/compareView.ts`, `browseView.ts`, `lineageTree.ts`, `treeLayout.ts` | Compare, browse, tree (layout written from scratch) |
| `ui/printView.ts` | Print-only document for "Save as PDF" |
| `ui/widgets.ts`, `dom.ts`, `format.ts`, `state.ts` | Shared building blocks; `PanelState` discriminated union |
| `tests/fixtureBackend.ts` | Test double serving real Go-built profiles (Vitest and Playwright) |

## Data model in one paragraph

Every displayed fact is a `Sourced[T] = {value, prov}`. `prov` is a `Provenance`: source name,
record ID, a URL a person can open, fetch time, kind (curated / crowdsourced / derived), licence,
cache flags, an optional note, and `atRank` when the fact belongs to an ancestor such as the genus.
The `PathogenProfile` never contains `null` lists, so an empty list means "not available".
`coverage.perField` lists every field as filled, not available or not applicable for the group.

## What is stored on disk

| What | Where (macOS) | Notes |
|---|---|---|
| API response cache | `~/Library/Caches/PathogenExplorer/http/` | SHA-256 checked, LRU 200 MB |
| Settings (theme, window) | `~/Library/Application Support/PathogenExplorer/settings.json` | corrupt file → moved aside, defaults |
| Saved organisms and folders | `…/PathogenExplorer/library.json` | same corruption handling; version 2 |
| Which saved organism used each cached response | `~/Library/Caches/PathogenExplorer/http/tags.json` | index only; rebuilt from zero if corrupt |
| Schema-drift log | `…/PathogenExplorer/diagnostics.log` | 1 MB cap, rotates, no personal data |

On Windows and Linux the same files live in `os.UserCacheDir()` and `os.UserConfigDir()`.

## Build and runtime

- `wails3 build` (via `Taskfile.yml`):
  1. generates the TypeScript bindings from Go;
  2. builds the frontend with Vite into `ui/dist`;
  3. compiles Go with `ui/dist` embedded.
- The web view only ever loads the embedded files. A strict Content-Security-Policy blocks remote
  scripts, styles, images and connections.
- `frontend/` is its own (empty) Go module, so Go tooling never compiles code inside `node_modules`.

See also: [ALGORITHMS.md](../ALGORITHMS.md), [SECURITY.md](SECURITY.md), [TESTING.md](TESTING.md),
[DECISIONS.md](DECISIONS.md).
