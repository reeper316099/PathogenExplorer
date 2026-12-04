# Decision log

Short records of choices that shaped the project: what was decided, why, and what we gave up.
Newest last.

| # | Date | Decision | Why | Trade-off |
|---|---|---|---|---|
| 1 | 2026-11-30 | **Wails v3.1.0** (not v2) | v3 became stable (3.0.0 on 2026-10-26). Its binding generator keeps Go generics (`Sourced<T>`), which was tested in a probe. | v3 has been stable only ~5 weeks; v2.17.1 remains the fallback |
| 2 | 2026-11-30 | **TypeScript 6.0.3**, not 7 | typescript-eslint 8.74 supports `<6.1` | Misses TS 7 speedups |
| 3 | 2026-11-30 | NCBI limit **3 req/s** (published 5) | Stay well below published limits | Slower first load on cold cache |
| 4 | 2026-11-30 | **No optional NCBI API key** in v0.1 | One user plus a cache is enough; avoids a keychain dependency | Can't go above 3 req/s |
| 5 | 2026-11-30 | **Never use Wikidata P2176** (drug used for treatment) | Mixes trial candidates with approved drugs; unsafe next to treatment content | No drug list in the app |
| 6 | 2026-11-30 | **CDC and WHO are link-out only** | CDC syndication forbids redistribution; WHO publications are CC BY-NC-SA | Less text in the app |
| 7 | 2026-11-30 | **No geography, map or images** in v1 | No verified open region source (GBIF reflects sampling effort); image licences vary per file | Regions always "not available" |
| 8 | 2026-11-30 | **BacDive** for bacterial morphology | Curated, CC BY 4.0, no account since Feb 2026; joined by type strain and verified NCBI ID | Bacteria only; type strain may differ from other strains |
| 9 | 2026-11-30 | Wikidata queries use **UNION, not joins** | A joined query hit LIMIT for SARS-CoV-2 and silently dropped rows | Two queries per profile |
| 10 | 2026-11-30 | Disease→organism list mappings need an **evidence page** | Never guess; 14 mappings dropped (incl. group A/B strep) | Some well-known organisms missing from the seed |
| 11 | 2026-11-30 | **Generic User-Agent**, no repo URL | User decision: shared, non-identifying UA; privacy | Wikimedia prefers contact info |
| 12 | 2026-11-30 | Added **golang.org/x/net/html** | Safe HTML → text for MedlinePlus; hand-rolled stripping is error-prone | One extra dependency (user approved) |
| 13 | 2026-11-30 | **jsdom 29.1.1** | jsdom 30+ needs Node ≥ 22.22; this machine has 22.15 and Node was not upgraded | Older jsdom for tests only |
| 14 | 2026-11-30 | Header gradient end **#1b7e54** | White text on #22A06B is 3.33:1 (fails WCAG); same hue darkened to 5.05:1 | Slightly darker header than the spec color |
| 15 | 2026-12-01 | Ancestor list membership uses NCBI's **full parent chain** | SARS-CoV-2's WHO listing is at the subgenus *Sarbecovirus*, which major-rank lineages skip | — |
| 16 | 2026-12-01 | **Skip SNOMED CT** lookup for MedlinePlus | Measured: +1 of 48 diseases, +0 organisms; TB has neither code | Treatment summaries stay rare |
| 17 | 2026-12-01 | **PDF = OS print dialog** over a print stylesheet | Wails v3 exposes `Window.Print()` on all three OSes; no PDF library needed | Native dialog not automatable; layout verified with Chromium's PDF engine |
| 18 | 2026-12-01 | Seed list stores **NCBI lineages** (schema v3) | The browse tree is drawn offline from verified data | Seed must be rebuilt when lineages change |
| 19 | 2026-12-01 | Unlabeled Wikidata items fall back to **taxon name (P225)**, else "Wikidata item Q… (no English label)" | Spot-check found *Homo sapiens* (Q15978631) shown as a bare ID; P225 is language-independent and still sourced | One more optional line in the fixed query |
| 20 | 2026-12-01 | Genome sizes record and display **organelle exclusion** | NCBI Datasets' total leaves out organelle sequences (T. gondii differs from E-utilities by exactly its apicoplast) | — |
| 21 | 2026-12-01 | CI and release use **only official `actions/*`**, pinned to commit SHAs; linters installed with `go install` at fixed versions | No third-party code runs with repository access | A little more YAML than the community actions |
| 22 | 2026-12-01 | Linux builds use Wails 3.1's default **GTK 4 + WebKitGTK 6.0** | GTK 3 support was removed in Wails 3.1 | Needs Ubuntu 24.04+ / Debian 13+ for the .deb |
| 23 | 2026-12-01 | Windows installer installs **per user** (no admin prompt), plus a portable .exe | Students often lack admin rights on lab or school machines | Not installed for all users of a PC |
| 24 | 2026-12-01 | macOS release is a **universal** (Intel + Apple Silicon) .app, ad-hoc signed (zip in v0.1.0; DMG + zip from v0.1.1) | One download for every Mac; Apple Silicon refuses fully unsigned code | 2× binary size (11 MB zip) |
| 25 | 2026-12-01 | macOS download is a **DMG** (drag to Applications), with the zip kept alongside | What Mac users expect; stops people running the app from Downloads | One more step in the release job |
| 26 | 2026-12-01 | Minimum macOS is **13 Ventura**, not 12 | Go 1.27's linker sets the minimum to 13.0 (`cmd/link/internal/ld/macho.go`); claiming 12 was wrong | Macs stuck on macOS 12 can't run it |
| 27 | 2026-12-01 | App version is a **constant checked by a test** against `build/config.yml` and `package.json` | v0.1.0 shipped reporting "0.1.0-dev" because the planned `-ldflags` override was never wired into the release | Version is bumped in code, not injected at build time |
| 28 | 2026-12-01 | App icon drawn in-house (SVG → PNG → .icns/.ico); the template's `Assets.car` removed | 0.1.0 shipped the Wails placeholder icon. Building `Assets.car` (the macOS 26 Icon Composer format) needs Xcode 26's `actool`, which neither this machine nor the macOS 15 CI runner has, and a stale one would override the new icon | macOS 26+ shows the classic .icns icon instead of a Liquid Glass one. `build/appicon.icon` keeps the updated source for later |
| 29 | 2026-12-01 | Linux release ships **.deb, .rpm and .tar.gz; no AppImage** | Wails' AppImage step downloads linuxdeploy and the AppImage runtime from moving "continuous" builds (URLs hard-coded in Wails). One failed download broke the first v0.1.1 release | Distros without .deb/.rpm need GTK 4 + WebKitGTK 6.0 installed for the .tar.gz |
| 30 | 2026-12-01 | Every opened organism is **saved** (cap 2,000); Recents and Favorites are views of that list | Matches VariantScope; the dashboard needs the full list | `library.json` v2 (v1 upgraded on load) |
| 31 | 2026-12-01 | Per-organism size from **cache tags** in a sidecar `tags.json`, not in each entry's header | Adding a tag to a shared entry would otherwise mean rewriting the whole file; the index can be lost without losing data | Sizes reset to zero if the index is corrupt |
| 32 | 2026-12-01 | One `EditLibrary(op)` method for all folder and organism changes | Keeps the bound surface small (21, not 27) while Go validates each kind separately | A tagged-union argument instead of one method per action |
| 33 | 2026-12-01 | Folders are **labels** (an organism can be in several); delete modes as in VariantScope | Users file one organism under several topics (e.g. "Respiratory" and "Exam 2") | An organism filed in folders no longer shows at the top level |
| 34 | 2026-12-03 | **Ship the curated organisms' data inside the app** as merged profiles; built-in is the default and never refreshes itself | User decision: no rate limits, instant and offline from first launch. Merged profiles are far smaller than raw API responses (19 organisms: 36 KB gzip) | Data ages until the next release; merge-rule fixes need a re-gather |
| 35 | 2026-12-03 | Live data **never overwrites** built-in data; it lives in a "Current data" tab, one source per card, fetched only on request | User decision: no mixed versions of a fact | Seeing newer values means opening that tab |
| 36 | 2026-12-03 | MedlinePlus Connect links to other `nih.gov` sites are skipped; any other host is still schema drift | Real responses mix them, and v0.2.0 discarded the whole answer | — |
