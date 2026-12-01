# Phase 7 report: full testing pass

2026-11-30 (MST; file names use the UTC date 2026-12-01), macOS 27 on Apple M2 (16 GB). Labels used below: **ran and passed**, **ran and failed**,
**not run**. Live-network results are marked LIVE with their time; everything else replays recorded
fixtures.

## PASS/FAIL checklist

| # | Check | Result |
|---|---|---|
| 1 | `go vet`, `gofmt -l` (empty), golangci-lint v2.15.0 | **PASS** (0 issues, after fixing 1 errorlint finding in the new spot-check tool) |
| 2 | `go test -race ./...` (20 packages) | **PASS** |
| 3 | Coverage across internal packages | **PASS** — total 85.3%. netlayer 85.3%, cache 83.2%, resolve 85.3%, merge 98.1%, search 95.8% (also fetch 89.3%, compare 84.7%, browse 90.4%, export 95.5%, safety 96.6%, seed 91.7%) |
| 4 | govulncheck | **PASS** (no vulnerabilities) |
| 5 | Frontend: `tsc --noEmit` strict, ESLint (no `any`, no `!`), Prettier | **PASS** |
| 6 | Vitest (68 tests incl. property tests) | **PASS** |
| 7 | Playwright UI flows (16) + screenshots (38) + print PDF (headless, test double) | **PASS** (55/55) |
| 8 | Fact spot-check vs independent sources, 11 organisms / 5 groups (LIVE 2026-11-30 20:13 MST) | **PASS**: 88 comparisons, 0 mismatches. The first run found 3, all explained and fixed (below) |
| 9 | Treatment audit, every test organism | **PASS**: fixtures (Vitest DOM audit) and LIVE (`tools/livesmoke`). Banner present, every summary attributed and dated, no numbers/doses/durations, link-outs always present |
| 10 | Live smoke: 5 hosts plus 18 organisms (+ merged and deleted IDs), per source | **PASS** (LIVE 2026-11-30 20:20 MST, after the final Wikidata query change). 0 schema-drift entries, 0 FAIL lines. See `docs/verification/livesmoke-2026-12-01.txt` |
| 11 | Security: only 18 documented methods bound; argument validation | **PASS** (`TestBoundMethodsAreExactlyTheDocumentedOnes`, `TestArgumentValidation`) |
| 12 | Security: network layer rejects non-allowlisted hosts, http, oversize, bad redirects | **PASS** (netlayer tests + live smoke refusals) |
| 13 | Security: opener rejects non-allowlisted links | **PASS** (opener tests, `OpenExternal` test, Playwright link-out flow) |
| 14 | Security: no remote content in the web view | **PASS**: strict CSP in the shipped `index.html`; no remote `<script>/<link>/<img>`. The only URLs in the bundle are inert strings (link-out targets, SVG namespace, zod identifiers, a Wails help link) |
| 15 | Performance numbers (below) | **PASS** (measured) |
| 16 | Screenshots of every main view, light and dark | **PASS**: 38 PNGs in `docs/screenshots` plus print preview |
| 17 | Real app launch on macOS | **PASS**: launched hidden, frontend runtime connected under CSP, quit cleanly |
| 18 | Windows and Linux builds and UI | **not run** (Phase 8 CI) |
| 19 | Native print dialog, native save dialog, real window clicked through | **not run** (stubbed or headless; see TESTING.md) |

## Spot-check: app vs independent sources (LIVE)

The independent sources are services and files the app never uses:
- **NCBI E-utilities** (the app uses NCBI Datasets);
- **the genome FASTA itself**, with G+C counted directly;
- **the Wikidata entity API** (the app uses SPARQL).

Full table: [verification/spotcheck-2026-12-01.md](verification/spotcheck-2026-12-01.md).

| Organism (group) | ID, name, rank | Lineage order | Genome size | GC% (counted from FASTA) | Disease link | Host / transmission |
|---|---|---|---|---|---|---|
| *E. coli* (bacterium) | ✅ | ✅ | ✅ 4,641,652 | ✅ 50.79 | ✅ | not available |
| *S. aureus* (bacterium) | ✅ | ✅ | ✅ 2,821,361 | ✅ 32.87 | ✅ | not available |
| *M. tuberculosis* (bacterium) | ✅ | ✅ | ✅ 4,411,532 | ✅ 65.61 | ✅ tuberculosis | ✅ airborne |
| SARS-CoV-2 (virus) | ✅ no rank | ✅ | ✅ 29,903 | ✅ 37.97 | ✅ | ✅ host |
| HIV-1 (virus) | ✅ no rank | ✅ | ✅ 9,181 | ✅ 42.12 | not available | ✅ *Homo sapiens* |
| HSV-1 (virus) | ✅ no rank | ✅ | ✅ 152,222 | ✅ 68.30 | ✅ herpes simplex | ✅ transmission |
| *C. albicans* (fungus) | ✅ | ✅ | ✅ 14,282,666 | ✅ 33.46 | ✅ | not available |
| *A. fumigatus* (fungus) | ✅ | ✅ | ✅ 29,384,958 | ✅ 49.80 | ✅ aspergilloma | not available |
| *P. falciparum* (protozoan) | ✅ | ✅ | ✅ 23,292,622 | ✅ 19.34 | ✅ malaria | ✅ *Anopheles* |
| *T. gondii* (protozoan) | ✅ | ✅ | ✅ (organelle explained) | not checked (file > 12 MB) | ✅ | ✅ transmission |
| *T. solium* (helminth) | ✅ | ✅ | ✅ 129,810,970 | not checked (file > 12 MB) | ✅ | ✅ pig |

### Mismatches found on the first run, and what was done

1. **HIV-1 host displayed as a bare ID ("Q15978631").**
   - *Cause:* the Wikidata item for *Homo sapiens* currently has no English label, so the label
     service returned the ID.
   - *Fix:* when an item has no English label, the app now uses its Wikidata taxon name (P225, a
     language-independent scientific name). Otherwise it says "Wikidata item Q… (no English label)".
     This affects HIV-1, SARS-CoV-2, *P. falciparum* and *T. solium*.
2. **_T. gondii_ genome size differed by 34,996 bp.**
   - *Cause:* NCBI Datasets' total leaves out organelle sequences, and E-utilities' total includes
     them. The assembly has 1 organelle (the apicoplast, ~35 kb).
   - *Fix:* the app now records `number_of_organelles`, and the Genome tab says "excludes 1
     organelle sequence". The spot-check counts this as explained only when E-utilities lists exactly
     that many extra replicons.
3. **HSV-1 disease link: HTTP 429 from Wikidata** during the check.
   - *Cause:* a problem with the checking tool, not the app.
   - *Fix:* the tool now paces Wikidata at 0.5 requests/s and waits out Retry-After up to 90 s.

The fixtures were re-recorded after fix 1 (the Wikidata query gained one optional line), and every
check above was re-run.

### Data-quality findings (shown honestly, not changed)

- **Cell lines listed as hosts.** Wikidata lists lab cell lines (Caco-2, HEK293T, Huh-7, Vero) as
  "hosts" of SARS-CoV-2. They're shown because the source states them, badged **crowd-sourced**.
- **Diseases are often narrow.** The first disease Wikidata links can be specific, e.g. "avian
  colibacillosis" for *E. coli* or "2020 COVID-19 pandemic in Arizona" for SARS-CoV-2. The app lists
  all linked diseases alphabetically and doesn't pick a "main" one.

## Performance (macOS, Apple M2, home network)

| Measure | Result |
|---|---|
| Profile, cold (empty cache, LIVE) | 3.2–5.6 s across 18 organisms, median ≈ 3.9 s. Bound by the polite per-host rate limits (NCBI 3/s for ~7 requests, Wikidata 1 per 2 s) |
| Profile, cached | 20–91 ms |
| Search, cold / cached (LIVE) | 0.67–0.71 s / 15–20 ms |
| Merged-ID resolution, cold | 471 ms |
| Memory at idle (app process) | 97 MB RSS (35 MB physical footprint) |
| Memory at idle (WebKit helpers: content, GPU, networking) | ≈ 77 MB RSS combined |
| macOS `.app` size | 12 MB (5.8 MB zipped); unsigned |
| Windows / Linux installer size | not run (Phase 8) |

These are backend timings measured by `tools/livesmoke`. They don't include the frontend's render
time, which wasn't measured in the native window.

## How to reproduce

```bash
go run ./tools/livesmoke
```

```bash
go run ./tools/spotcheck
```

```bash
wails3 task test
```

```bash
cd frontend && npx playwright test
```
