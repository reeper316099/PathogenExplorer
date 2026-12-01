# Phase 9 report: deliverables

2026-11-30 (MST).

## Deliverables checklist

| # | Deliverable | Where | Status |
|---|---|---|---|
| 1 | Full repo: lint-clean, typecheck-clean, tests passing, no TODOs or placeholder text in shipped code | whole repo | See "Final checks" below |
| 2 | README: pitch, screenshots, download links (filled in with the real repo), features, "How it works" diagram, honest science and safety, validation numbers, how to run, unsigned-app steps, security, limitations, "What I learned" TODO | [README.md](../README.md) | Done |
| 3 | ALGORITHMS.md: resolve and merge, coverage, search ranking and fuzzy matching, tree layout, seed generation, caching and rate limits | [ALGORITHMS.md](../ALGORITHMS.md) | Done in earlier phases. Phase 7's organelle and Wikidata-label rules added now |
| 4 | DATA-SOURCES.md: every source with base URL, endpoints, licence (short quotes), attribution, rate limits, date accessed. The About page mirrors it | [DATA-SOURCES.md](../DATA-SOURCES.md) | Done. All 6 licence and policy links checked: HTTP 200 |
| 5 | LICENSE (MIT) plus a statement that data and text belong to their providers | [LICENSE](../LICENSE) | Done |
| 6 | CHANGELOG starting at v0.1.0, release-note style | [CHANGELOG.md](../CHANGELOG.md) | Done |
| 7 | Numbered git and GitHub steps | below | Done |
| 8 | INTERVIEW.md: 10 first-person talking points | [INTERVIEW.md](../INTERVIEW.md) | Done |
| 9 | Five stretch features ranked by impact and effort | [README → Ideas for later](../README.md#ideas-for-later) | Done |

**One intentional TODO.** The README's "What I learned" section is marked TODO for you to write, as
the spec asked. It's documentation, not shipped code.

The copyright line in LICENSE and the app metadata say "PathogenExplorer contributors" rather than a
personal name. Change it if you'd like your name there.

## Git and GitHub steps

Steps 1–3 are **already done**: the repo exists at `reeper316099/PathogenExplorer`, `main` is
pushed, and CI is green. They're listed so the process is complete.

1. Create an empty public repository on GitHub, without a README or licence (the project has both).
2. Connect the local project and push:

   ```bash
   git remote add origin https://github.com/<your-username>/<your-repo>.git
   ```

   ```bash
   git push -u origin main
   ```

3. Open the repo's **Actions** tab and confirm the **CI** workflow passes.
4. Replace the `<your-username>/<your-repo>` placeholders in `README.md` with your real repo path,
   then commit and push. (Done: they now point to `reeper316099/PathogenExplorer`.)
5. Optional dress rehearsal (builds every installer, publishes nothing): **Actions → Release → Run
   workflow**, or

   ```bash
   gh workflow run release.yml --ref main
   ```

6. Make sure `build/config.yml` (`info.version`) and `frontend/package.json` (`version`) both say
   `0.1.0`. They do now.
7. Tag the release and push the tag. This starts the release workflow:

   ```bash
   git tag -a v0.1.0 -m "PathogenExplorer v0.1.0"
   ```

   ```bash
   git push origin v0.1.0
   ```

8. Wait about 6 minutes, then open **Releases** on the repo page (or
   `https://github.com/reeper316099/PathogenExplorer/releases/tag/v0.1.0`). The release holds:
   - `PathogenExplorer-v0.1.0-macos-universal.zip`
   - `PathogenExplorer-v0.1.0-windows-amd64-setup.exe` and `…-portable.exe`
   - `PathogenExplorer-v0.1.0-linux-x86_64.AppImage`, `…-linux-amd64.deb` and `…-linux-x86_64.rpm`
   - `SHA256SUMS`
9. Download your OS's file and work through
   [MANUAL-CHECKLIST.md](MANUAL-CHECKLIST.md) with the live network on.

If the release workflow fails, fix it on `main`, then move the tag: `git tag -d v0.1.0`,
`git push origin :refs/tags/v0.1.0`, and repeat step 7.

## Stretch features, ranked

| Rank | Feature | Impact | Effort | Why this rank |
|---|---|---|---|---|
| 1 | Disease → organisms reverse lookup | High | Low | Answers a natural student question ("what causes malaria?") with Wikidata P828 data the app already uses. Needs one more fixed query and a search mode |
| 2 | Scheduled live-contract check that opens an issue on API drift | Medium | Low | `tools/livesmoke` already detects drift. It needs a weekly workflow with `issues: write`. It's the one scheduled job the spec allowed as a stretch |
| 3 | Antimicrobial-resistance data | High | High | Very useful, but needs a source with a clear licence, and the data varies by place and time, so the labeling must be careful |
| 4 | Code signing + auto-update | Medium | Medium | Removes the scary first-run warnings. Costs about $99/year (Apple) plus a Windows certificate |
| 5 | Verified world map of distribution | Medium | High | Only worth doing with a curated source. GBIF shows sampling effort, not range, and a wrong map looks authoritative |

## Final checks

Ran on 2026-11-30 on macOS 27 (Apple M2), using recorded fixtures with no network:

- `wails3 task lint` (golangci-lint, gofmt, ESLint, Prettier)
- `wails3 task typecheck`
- `wails3 task test` (`go vet`, `go test -race`, Vitest)

All three passed:

| Check | Result |
|---|---|
| Lint | 0 issues |
| Typecheck | clean |
| Go tests (race detector) | 20 packages pass |
| Vitest | 68/68 |
| Relative links in every Markdown document | 0 broken |
| `TODO`/`FIXME` in shipped code | 0 |

CI on GitHub runs the same checks on all three operating systems after the push.
