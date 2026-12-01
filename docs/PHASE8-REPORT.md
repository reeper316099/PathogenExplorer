# Phase 8 report: packaging and GitHub automation

2026-11-30 (MST). Results come from real GitHub Actions runs on this repository and from a local
macOS build. Nothing here uses the live data APIs.

## What was built

| File | What it does |
|---|---|
| `.github/actions/setup/action.yml` | Shared setup (a local composite action). Installs Go 1.27.4, Node 22, the Linux GTK/WebKit libraries and Wails CLI 3.1.0, runs `wails3 doctor`, runs `npm ci`, generates bindings and builds the frontend |
| `.github/workflows/ci.yml` | Runs on every PR and push to `main`. Lint and typecheck (golangci-lint, gofmt, go vet, govulncheck, tsc, ESLint, Prettier). `go test -race` and Vitest on **Ubuntu 24.04, Windows Server 2025 and macOS 15**. Playwright flows. A production build on all three. **Fixtures only, no live network** |
| `.github/workflows/release.yml` | On a `v*` tag: checks that the version matches the tag, tests, packages each OS, writes `SHA256SUMS`, and creates the GitHub Release. Can also be run by hand as a **dry run** that builds the packages without publishing |
| `docs/INSTALL.md` | Downloads per OS, the unsigned-app warnings and how to get past them, where the app keeps its files, what was tested where |
| `docs/MANUAL-CHECKLIST.md` | What to click through after the first release, including the whole test set |
| `docs/release-notes.md` | The text at the top of each GitHub Release |

**Security of the workflows:**
- Only official `actions/*` are used, each pinned to a full commit SHA, with the version in a
  comment:
  - checkout v7.0.1, setup-go v7.0.0, setup-node v7.1.0, upload-artifact v7.0.2,
    download-artifact v8.0.2.
  - setup-go v7.1.0 is newer, but it was only 2 weeks old, so I used v7.0.0.
- Default token permission is `contents: read`. Only the final publish job gets `contents: write`.
- `persist-credentials: false` on checkout.
- Tag names reach shell scripts through `env:` rather than `${{ }}` inside the script, which blocks
  script injection.
- Linters are installed with `go install` at fixed versions, not through third-party actions.
- actionlint v1.7.12 found no issues. It was run locally and is not part of CI.

**One third-party download, disclosed:** NSIS (the Windows installer builder) isn't on the
`windows-2025` runner image. The release job installs it from Chocolatey, pinned to **3.13.0**. Only
the Windows packaging step does this; CI never does.

## Packages (from the dry-run release, run 46570092943)

| OS | File | Size | Build |
|---|---|---|---|
| macOS 12+ | `…-macos-universal.zip` (Intel + Apple Silicon `.app`, ad-hoc signed) | 11.1 MB | CI ✅, plus locally |
| Windows | `…-windows-amd64-setup.exe` (NSIS, per-user, includes the WebView2 bootstrapper) | 7.0 MB | CI ✅ |
| Windows | `…-windows-amd64-portable.exe` | 13.2 MB | CI ✅ |
| Linux | `…-linux-amd64.deb` (depends on `libgtk-4-1`, `libwebkitgtk-6.0-4`) | 5.3 MB | CI ✅ |
| Linux | `…-linux-x86_64.rpm` | 5.4 MB | CI ✅ |
| Linux | `…-linux-x86_64.AppImage` (bundles its GTK/WebKit libraries) | 79 MB | CI ✅ |

I downloaded the .deb and inspected it. The maintainer is "PathogenExplorer contributors", with no
personal data, and the install paths and dependencies are correct.

## Verified facts behind the setup

- **Linux libraries.** Wails 3.1 links **GTK 4 + WebKitGTK 6.0** by default; GTK 3 needs a build tag
  and was removed in 3.1. I checked the `#cgo pkg-config` lines in wails v3.1.0. The apt packages are
  `build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`, matching Wails' own doctor package
  list.
- **`wails3 doctor`** reported "No issues found" on all three CI runners.
- **Windows** builds without cgo. **WebView2** is part of Windows 11 and current Windows 10. The NSIS
  installer includes Microsoft's bootstrapper for machines that lack it.

## CI results

| Run | Result |
|---|---|
| First CI run (46569135864) | **FAIL**: `TestRecordAppendsJSONLinesAndRotates` on Windows. The test kept the log file open while checking rotation, and Windows can't rename an open file (macOS and Linux can). The app code was correct, since it closes the file after every write. **Fixed** in the test |
| CI after the fix (46570082151) | **PASS**: lint 3 min; tests on Ubuntu 2 min, Windows 3 min, macOS 1 min; Playwright 1 min; builds 1–2 min each |
| Release dry run after the fix (46570092943) | **PASS**: all 6 packages built; the publish job correctly skipped (not a tag) |
| Local macOS universal build | **PASS**: `lipo` shows x86_64 + arm64; `codesign` shows ad-hoc; launched hidden, frontend connected, quit cleanly |

The NSIS version pin was added after this dry run. The next tagged release will exercise it; actionlint
passes.

## Honest limits

- **Unsigned.**
  - macOS shows "Apple could not verify… is free of malware". The fix is System Settings → Privacy &
    Security → **Open Anyway**. On macOS 15+, Control-click → Open no longer works.
  - Windows SmartScreen shows "Windows protected your PC / Unknown publisher". The fix is **More
    info → Run anyway**.
  - Exact steps are in [INSTALL.md](INSTALL.md).
- **Tested platforms.**
  - macOS 27 on Apple Silicon is the only place the app window has actually been opened.
  - The Intel half of the macOS build, Windows and Linux are **UNTESTED LOCALLY, verified only by
    CI**: tests pass and packages build there, but nobody has opened the window.
  - The UI runs in each OS's own web engine (WebKit, WebView2, WebKitGTK), so rendering can differ.
- The .deb needs Ubuntu 24.04+ or Debian 13+, because older distributions don't ship WebKitGTK 6.0.
  The AppImage needs FUSE 2.
- No Pages workflow and no scheduled data-refresh workflow, as the spec required. The scheduled
  live-contract check stays a stretch item.

## How to make a release

1. Make sure `build/config.yml` (`info.version`) and `frontend/package.json` (`version`) both say
   the new version.
2. Tag it and push the tag:

   ```bash
   git tag v0.1.0
   ```

   ```bash
   git push origin v0.1.0
   ```

3. The packages and `SHA256SUMS` appear on the Release page about 6 minutes later.
4. Work through [MANUAL-CHECKLIST.md](MANUAL-CHECKLIST.md).

To rehearse without publishing, run the dry run from the Actions tab (Release → Run workflow) or:

```bash
gh workflow run release.yml --ref main
```
