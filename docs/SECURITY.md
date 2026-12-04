# Security model

PathogenExplorer is an offline-capable desktop app with no server and no accounts. The things worth
protecting are:
- the user's machine: no remote code, no surprise file writes;
- the user's privacy: no personal data sent anywhere;
- the public servers we use: polite rates;
- readers: no harmful or misleading content.

## Network

- **One gate.** Only `internal/netlayer` makes HTTP requests. Every request is checked before it is
  sent:
  - https only, and the host must exactly match one of 5 allowlisted names. No wildcards, and
    look-alike hosts are rejected.
  - no credentials in URLs, and only `GET` (`POST` only for Wikidata SPARQL).
  - only the `Accept` and `Content-Type` headers can be set, so no cookies or auth headers ever
    leave.
  - redirects are re-checked against the same allowlist.
  - each host has a response size cap (0.5–4 MB) and a timeout.
- **User-Agent** is `PathogenExplorer/<version> (open-source desktop reference app)`. It carries no
  name, email or username.
- **Rate limits** stay below each source's published limit, and Retry-After is honored host-wide.
- **Verified** by `internal/netlayer/client_test.go` (blocked hosts never reach the test server) and
  by the live smoke test (`go run ./tools/livesmoke`).

## Web view

- **Strict CSP** (injected at build time):
  `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'`,
  plus `object-src`, `frame-src`, `base-uri` and `form-action` all set to `'none'`.
- **No remote content:** the app only loads its embedded build output.
- **No HTML from data:** all text is inserted with `textContent`. ESLint bans `innerHTML`,
  `outerHTML` and `insertAdjacentHTML`, and a unit test scans the source for them.
- MedlinePlus HTML is parsed into plain text in Go (`golang.org/x/net/html`). Markup never reaches
  the UI.
- External links are buttons that call Go's `OpenExternal`. Go opens them in the system browser only
  if the host is on a separate link allowlist (`internal/opener`). The web view itself never
  navigates.

## Bound methods (the attack surface between UI and Go)

Exactly 23 methods are exported, and `TestBoundMethodsAreExactlyTheDocumentedOnes` fails if one is
added without updating the list. Every argument is validated in Go:

| Argument | Check |
|---|---|
| Taxon IDs | `model.NewTaxonID`: 1 to 10⁹ |
| Search text | ≤ 400 characters, no control characters |
| Group | one of six known values |
| Theme | one of three values |
| URLs | opener allowlist |
| Library changes (`EditLibrary`) | one of seven fixed kinds; folder IDs must match `f` + digits and exist; names 1–60 characters, no control characters, unique among siblings; nesting ≤ 6 levels and never into itself; at most 2,000 taxon IDs per request |
| Current data (`CheckSource`) | a built-in organism's taxon ID and one of six fixed source names; it only ever asks the allowlisted hosts |
| Cache tags | taxon IDs only (letters, digits, `-`, `:`; ≤ 40 characters); the tag index is a separate file, so a corrupt one only resets size figures |

Errors come back as typed `APIError` values, never raw stack traces.

## Files

- **Writes happen only after the native save dialog.** Exports (CSV, JSON) force the right extension
  and are capped at 5 MB. A cancelled dialog writes nothing.
- **App data** (cache, settings, library, diagnostics) lives in the per-user OS directories with
  `0600`/`0700` permissions. Writes are atomic (temp file + rename).
- **Deleting saved organisms** removes only cache entries tagged with them alone; responses another
  saved organism also uses are kept.
- **Corrupt files never crash the app:**
  - corrupt cache entries are detected by SHA-256 and deleted;
  - a corrupt settings or library file is moved aside and replaced by defaults.
- **Cache keys** are validated as 64 hex characters, so a key can never escape the cache directory.

## Queries and injection

- **SPARQL:** the two Wikidata queries are fixed templates. The only inserted values are re-validated
  numeric taxon IDs inside string literals. `sparql_test.go` feeds hostile strings and checks that the
  query equals its template.
- **CSV:** cells starting with `= + - @`, tab or carriage return get an apostrophe prefix, so a
  spreadsheet won't run them as formulas.
- **MedlinePlus:** only codes matching the ICD-10-CM format are ever sent.

## Content safety

- **Treatment:**
  - only verbatim first sentences from a named source, and only if they contain no numbers, doses,
    durations or schedules;
  - a standing banner, and link-outs for everything else;
  - Wikidata's "drug used for treatment" is never queried.

  Checked by `internal/safety` tests, the merge treatment test, and a UI audit across all test
  organisms.
- **Biosafety:** culture-collection numbers, growth media, isolation and lab-safety data are never
  parsed or shown. BacDive's type-strain number is used only internally to look up morphology.

## Dependencies

- Versions are pinned exactly (`go.sum`, `package-lock.json`). `govulncheck ./...` reported no
  vulnerabilities at the time of writing.
- A remote-download task from the Wails template was removed so builds never fetch remote CSS.

## Not covered / known limits

- The app is **unsigned** on macOS and Windows. Users will see Gatekeeper / SmartScreen warnings.
  Phase 8 documents the steps.
- The native web views (WebKit, WebView2, WebKitGTK) are kept up to date by the operating system,
  not by this project.
