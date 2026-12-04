# PathogenExplorer

**A desktop reference for infectious organisms that shows the source of every fact.**

Type in an organism, like *E. coli*, SARS-CoV-2, *Plasmodium falciparum* or a tapeworm. You'll see
what it is, where it sits in the tree of life, how big its genome is, what diseases it causes, what
it infects, how it spreads, and what public health sources say about treatment and prevention. Data
comes live from five free, open sources (NCBI, Wikidata, Wikipedia, MedlinePlus, BacDive). The app
never makes anything up: every value links to its source, and anything missing says "not
available".

> **Educational reference only. Not medical advice.**

![E. coli overview, light theme](docs/screenshots/03-ecoli-overview-light.png)

| | |
|---|---|
| ![Search with a choice for "yeast"](docs/screenshots/02-search-yeast-light.png) | ![Genome tab for SARS-CoV-2](docs/screenshots/05-sarscov2-genome-dark.png) |
| ![Sources drawer](docs/screenshots/09-sources-drawer-light.png) | ![Lineage tree](docs/screenshots/17-lineage-tree-dark.png) |
| ![My organisms dashboard with folders](docs/screenshots/20-dashboard-light.png) | ![Inside a folder](docs/screenshots/21-dashboard-folder-dark.png) |
| ![Current data tab](docs/screenshots/23-current-data-light.png) | ![E. coli genome](docs/screenshots/04-ecoli-genome-dark.png) |

All screenshots, in light and dark: [docs/screenshots](docs/screenshots).

## Download

Get the latest version from **[Releases](https://github.com/reeper316099/PathogenExplorer/releases/latest)**.

| System | File |
|---|---|
| macOS 13 Ventura+ (Apple Silicon and Intel) | `PathogenExplorer-vX.Y.Z-macos-universal.dmg` (a `.zip` is also available) |
| Windows 10/11 | `…-windows-amd64-setup.exe` (no admin needed) or `…-portable.exe` |
| Linux | `…-linux-amd64.deb` (Ubuntu 24.04+ / Debian 13+), `…-linux-x86_64.rpm` (Fedora), or `…-linux-x86_64.tar.gz` (any distro with GTK 4 + WebKitGTK 6.0) |

**The apps are unsigned**, so macOS and Windows will warn you the first time:
- **macOS:** open the `.dmg` and drag the app to Applications. Open the app once and click
  **Done**. Then go to **System Settings → Privacy & Security → Open Anyway**.
- **Windows:** on "Windows protected your PC", click **More info → Run anyway**.

Full steps, checksums and Linux notes: [docs/INSTALL.md](docs/INSTALL.md).

## Features

- **Smart search.**
  - Works with scientific names, common names, old names and NCBI taxon IDs.
  - Tolerates typos ("staphylococus") and maps renamed organisms to their current names
    (*Clostridium difficile* → *Clostridioides difficile*).
  - Each result says why it matched. A vague term like "yeast" gives you a choice, never a guess.
- **Built-in data.** Profiles for the curated organisms ship inside the app: instant, offline from
  the first launch, dated, and never changed by itself.
- **Current data tab.** Ask one source at a time what it says today and compare it with what
  shipped. Live results never overwrite the built-in data.
- **Profiles with five data tabs.**
  - **Overview:** names, lineage, rank, summary, curated lists.
  - **Biology:** Gram stain, shape, motility, size.
  - **Genome:** every reference assembly, its size and GC%.
  - **Disease & spread:** diseases, hosts, transmission, body sites, vaccines.
  - **Treatment & prevention:** attributed, safety-filtered, always with links to the full
    CDC/WHO/MedlinePlus pages.
- **Provenance on every value.** Source, record ID, link, date, and a **curated** or
  **crowd-sourced** badge. Disagreements between sources are shown, never hidden.
- **Coverage meter.** How complete each profile is, counting only the fields that apply to that
  kind of organism.
- **Compare** two organisms side by side; export as CSV.
- **Browse** 145 organisms from official WHO and CDC priority lists, by group or by list, or as an
  interactive **lineage tree**.
- **Export** a profile as JSON (with full provenance), or print / save it as PDF.
- **My organisms dashboard** (click the logo). Every organism you open is saved automatically and
  shown as a card with its size on disk, coverage, when its data was downloaded and an "Out of
  date" label when a source's data has aged. Organize them in **nested folders** (up to 6 levels;
  one organism can be in several), by menu or drag and drop. Refresh or delete each one; deleting a
  folder asks whether to keep its organisms and names any it would delete.
- **Offline-friendly.** Anything you've opened is cached and works without internet.
- **Light and dark themes.** Full keyboard navigation; contrast and colorblind-safe colors are
  tested.

## How it works

```
 ┌──────────────────────────── Desktop window (OS web view) ────────────────────────────┐
 │  TypeScript UI  ·  strict CSP: loads nothing from the internet  ·  zod checks every   │
 │  reply from Go                                                                        │
 └───────────────────────────────────────┬──────────────────────────────────────────────┘
                                         │  23 bound Go methods (typed, generated bindings)
 ┌───────────────────────────────────────▼──────────────────────────────────────────────┐
 │  Go back end                                                                          │
 │   resolve:  whatever you typed ─► one NCBI taxon ID (handles renames, merges, typos)  │
 │   built-in: curated organisms are answered from data shipped in the app (no network)  │
 │   profile:  otherwise ask each source for that ID ─► merge with provenance                      │
 │             (no silent winners, conflicts kept, genus-level data labeled,             │
 │              coverage counted)                                                        │
 │   fetch:    disk cache (200 MB, SHA-256 checked, TTL per source, stale if offline)    │
 │   netlayer: allowlist of 5 HTTPS hosts · per-host rate limits · Retry-After ·         │
 │             backoff · size caps · dedupe · cancel                                     │
 └───────────────────────────────────────┬──────────────────────────────────────────────┘
                                         │  HTTPS, generic User-Agent, no keys
   NCBI Datasets · Wikidata SPARQL · Wikipedia REST · MedlinePlus Connect · BacDive API
```

More detail:
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): every package and module.
- [ALGORITHMS.md](ALGORITHMS.md): resolve and merge rules, coverage, search ranking, tree layout,
  seed list, caching and rate limits.
- [DATA-SOURCES.md](DATA-SOURCES.md): every source with endpoints, licence, attribution and limits.

## Honest science

- **Identity is by NCBI taxon ID** (NCBI's number for an organism group), never by name. Other
  sources are joined only through ID cross-references.
- **Ranks are shown as they are.** Many viruses are "no rank" records under a species (SARS-CoV-2
  sits under *Betacoronavirus pandemicum*). A fact known only for the genus is labeled "known at
  genus level".
- **Renames and merges are explained,** e.g. "Taxon ID 469598 was merged into 562 (*Escherichia
  coli*)".
- **Crowd-sourced data is badged.** Wikidata sometimes lists lab cell lines as "hosts" of
  SARS-CoV-2. The app shows what the source says, labeled, rather than quietly editing it.
- **Being on a list is a fact about the list.** Taxonomy alone never makes an organism "a
  pathogen". *Bacillus subtilis* and *Toxoplasma gondii* are on none of the bundled lists, and the
  app says so.
- **No borrowing between relatives.** HIV-1's diseases are attached to a different Wikidata taxon,
  so HIV-1 shows "not available" rather than a guess.

## Safety

- **No doses, regimens or treatment schedules.** Treatment text is at most one attributed sentence
  from MedlinePlus, and only if it contains no numbers or dose, duration or frequency words.
- **No drug lists.** Wikidata's "drug used for treatment" mixes trial candidates with approved
  drugs, so it isn't used.
- **No biosafety-sensitive content** (no culture, growth or lab-handling data).
- A **"not medical advice" banner** is always on the Treatment tab, with links to the full CDC, WHO
  and MedlinePlus pages.
- An automated **treatment audit** checks every test organism against these rules, both on
  recorded data and live.

## Validation

| Check | Result |
|---|---|
| Fact spot-check against **independent** sources (NCBI E-utilities, the Wikidata entity API, G+C counted from the genome files), 11 organisms across 5 groups | **88 comparisons, 0 mismatches** (3 issues found on the first run, all fixed) |
| Built-in data vs independent sources (0.3.0), 8 organisms | **64 comparisons, 0 mismatches** |
| Live smoke test, 18 organisms + merged and deleted IDs | **All PASS**, 0 schema-drift entries |
| Go tests with the race detector | 22 packages pass; **86.4%** (measured at 0.2.0) of `internal/` covered, counting every test (`-coverpkg=./internal/...`). Some packages are mostly tested from others: `merge` is 80.6% from its own unit tests and 98.1% with the profile integration tests; `resolve` is tested only through search and app tests |
| Frontend | Vitest **79/79**; Playwright **71/71** (UI flows incl. dashboard, drag and drop and Current data; light/dark screenshots; print layout) |
| CI on Ubuntu 24.04, Windows Server 2025, macOS 15 | Lint, tests and builds pass on all three |
| First profile load, empty cache (live) | 3.2–5.6 s (set by polite rate limits) |
| Same profile from cache | 20–91 ms |
| Idle memory (macOS, app process) | 97 MB |
| App size | macOS universal 11 MB (.dmg or .zip); Windows installer 7 MB; Linux .deb 5.3 MB |

Measured on 2026-11-30 on macOS 27, Apple M2. Details: [docs/PHASE7-REPORT.md](docs/PHASE7-REPORT.md)
and [docs/verification](docs/verification).

## Run it yourself

You'll need **Go 1.27+**, **Node 22.12+** and the **Wails v3 CLI**:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

On Linux, also install `build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`. Then check
your setup:

```bash
wails3 doctor
```

| Task | Command | Uses the live network? |
|---|---|---|
| Run in development mode (hot reload) | `wails3 dev` | yes |
| Go tests (race detector) + Vitest | `wails3 task test` | no (recorded fixtures) |
| Lint everything | `wails3 task lint` | no |
| TypeScript strict check | `wails3 task typecheck` | no |
| UI flows in headless Chromium | `cd frontend && npm run e2e` | no (test double) |
| Re-record API fixtures | `wails3 task fixtures` | **yes** (slow, polite) |
| Live smoke test | `wails3 task smoke` | **yes** |
| Fact spot-check vs independent sources | `go run ./tools/spotcheck` | **yes** |
| Build the app for this OS | `wails3 build` | no |
| Build installers for this OS | `wails3 task package` | no |

On a fresh clone, run `cd frontend && npm ci` once first. Testing details:
[docs/TESTING.md](docs/TESTING.md).

## Releasing

Pushing a tag like `v0.1.0` makes GitHub Actions do the rest:
1. Build and test on macOS, Windows and Linux.
2. Package the installers.
3. Attach them, with `SHA256SUMS`, to a GitHub Release.

Steps are below and in [docs/PHASE8-REPORT.md](docs/PHASE8-REPORT.md). After a release, click
through [docs/MANUAL-CHECKLIST.md](docs/MANUAL-CHECKLIST.md).

## Security

- The web view has a **strict content security policy**: no remote scripts, styles, images or
  connections.
- Go exposes exactly **23 methods** to the UI (a test enforces the list), and validates every
  argument.
- Network access is limited to an **allowlist of 5 HTTPS hosts**, with size caps and safe redirects.
  External links open in your browser only if they're on a separate link allowlist.
- **No accounts, keys or tracking.** The User-Agent is generic. Settings, favorites and the cache
  stay on your computer.
- Files are written only through the native save dialog, with fixed extensions and a 5 MB cap.
- CI and release workflows use only official GitHub actions, pinned to commit SHAs, with read-only
  tokens except when publishing.

Full details: [docs/SECURITY.md](docs/SECURITY.md).

## Limitations

- **No geography, map or images yet.** No free source has verified distribution data.
- **Coverage depends on the sources.** For example, only 6 of 19 test organisms have host data.
- **Crowd-sourced data can be wrong.** It's labeled, not corrected.
- **Treatment content is minimal on purpose.** Use the linked CDC, WHO and MedlinePlus pages.
- **The app window has only been tested by hand on macOS (Apple Silicon).** Windows and Linux are
  verified by CI only. Each OS renders the UI with its own web engine, so small visual differences
  are possible.
- **Not every well-known organism is built in.** SARS-CoV-2, HSV-1 and *Toxoplasma gondii* are not on the curated list, so they load from the internet.
- **Many virus entries are sparse,** because the list names the virus species while Wikidata files information under the virus below it.
- **The installers are unsigned.**
- **A first load takes a few seconds** because the app stays well under each source's rate limit.

## Ideas for later

Ranked by impact for effort:

| # | Idea | Impact | Effort |
|---|---|---|---|
| 1 | **Disease → organisms reverse lookup** (search "malaria", get the *Plasmodium* species). The Wikidata P828 data is already fetched | High | Low |
| 2 | **Scheduled live-contract check** that opens a GitHub issue when a source's API changes shape (`tools/livesmoke` already detects it) | Medium | Low |
| 3 | **Antimicrobial-resistance data** from a source with a clear open licence, with strong "varies by place and time" labeling | High | High |
| 4 | **Code signing + auto-update** (Apple Developer ID, Windows certificate) to remove the install warnings | Medium | Medium (and costs money) |
| 5 | **Verified world map of distribution**, only if a curated, licence-clear source exists. GBIF alone shows sampling effort, not range | Medium | High |

## What I learned

> **TODO (for me to write):** what I learned building this, in my own words.

## License

Code: [MIT](LICENSE). Data and text belong to their providers under their own licences (NCBI, CC0
Wikidata, CC BY-SA Wikipedia, public-domain MedlinePlus, CC BY BacDive). See
[DATA-SOURCES.md](DATA-SOURCES.md) and [data/NOTICE.md](data/NOTICE.md).
