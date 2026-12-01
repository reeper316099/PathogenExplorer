# Changelog

All notable changes to PathogenExplorer. Versions follow [Semantic Versioning](https://semver.org/).

## [0.1.1]

### What's new

- **macOS download is now a disk image (.dmg).** Open it and drag PathogenExplorer onto
  Applications. It's the same universal app (Apple Silicon + Intel). The `.zip` is still available.
- **PathogenExplorer has its own icon**, a magnifying glass over a rod-shaped bacterium in the
  app's colours, on every platform. 0.1.0 still used the Wails framework's placeholder icon. The DMG
  window has its own background with install and first-launch instructions.

- **Linux: a `.tar.gz` replaces the AppImage.** Building the AppImage meant downloading moving,
  unpinned tools during every release (and one such download broke a release build). The `.deb`
  and `.rpm` are unchanged. The `.tar.gz` runs on any distribution with GTK 4 and WebKitGTK 6.0.

### Fixes

- **The About page, exports and the User-Agent now show the real version.** In 0.1.0 they said
  "0.1.0-dev". A test now keeps the app's version in step with the installer metadata.
- **Correct minimum macOS: 13 Ventura.** 0.1.0 claimed macOS 12, but the Go toolchain it's built
  with requires 13. The app's Info.plist now declares 13.0, so macOS 12 refuses it with its
  standard "requires a newer version of macOS" notice instead of trying to start it. (Untested: no
  macOS 12 machine was available.)

## [0.1.0] — first release

PathogenExplorer is a desktop reference for infectious organisms (bacteria, viruses, fungi, protozoa
and helminths). Every fact shows where it came from, and every gap is shown as a gap.

### What's new

- **Search that understands biology.**
  - Search by scientific name, common name, old name or NCBI taxon ID.
  - Typos are forgiven: "staphylococus aureus" finds *Staphylococcus aureus*.
  - Old names lead to the current one: *Clostridium difficile* → *Clostridioides difficile*,
    *Candida auris* → *Candidozyma auris*.
  - Every result says **why** it matched. Vague searches like "yeast" or "strep" show a choice
    instead of a guess.
- **One profile per organism, from five open sources.** NCBI, Wikidata, Wikipedia, MedlinePlus and
  BacDive feed these tabs:
  - **Overview**: names, lineage, rank, summary, curated lists.
  - **Biology**: Gram stain, shape, motility, size.
  - **Genome**: every reference assembly with size and GC%.
  - **Disease & spread**: diseases, hosts, transmission, body sites, vaccines.
  - **Treatment & prevention**: safety-filtered, attributed and dated, with a standing banner.
- **Provenance everywhere.**
  - Every value carries its source, record ID, link, date and a curated or crowd-sourced badge.
  - When sources disagree, the app shows both values.
  - Facts known only for the genus are labeled as such.
  - A **coverage meter** shows how much of each profile is filled.
- **Compare** two organisms side by side, and export the table as CSV.
- **Browse** the 145-organism curated starting list by group or by official WHO/CDC list. Explore
  it as a **lineage tree** you can drive with the mouse or keyboard.
- **Export** a profile as JSON (with full provenance), or print it / save it as PDF.
- **Favorites and recently viewed** organisms.
- **Works offline** for anything you've already opened. A cached copy is shown and marked stale when
  a source is unreachable.
- **Light and dark themes.** Keyboard navigation throughout; colors checked for contrast and
  colorblind safety.

### Safety and honesty

- No doses, regimens or treatment schedules, ever. Treatment content is short, attributed, filtered
  for numbers and durations, and always paired with links to the original pages.
- No drug lists. No biosafety-sensitive lab content.
- No made-up data. Missing values say "not available".
- Ranks, renames and crowd-sourced labels are shown honestly.

### Under the hood

- Go + Wails v3 desktop app with a strict content security policy. The web view loads nothing from
  the internet.
- A single network layer:
  - an allowlist of 5 hosts, HTTPS only;
  - polite per-host rate limits and a 200 MB disk cache;
  - a generic User-Agent with no personal data.
- No API keys or accounts needed.
- Checked against independent sources before release:
  - **88 facts spot-checked, 0 mismatches**, after 3 issues were found and fixed;
  - all 18 test organisms passed a live smoke test.

### Downloads

- macOS universal (.zip), Windows installer and portable .exe, Linux AppImage, .deb and .rpm.
- **Unsigned:** see [docs/INSTALL.md](docs/INSTALL.md) for how to open them.

### Known limitations

- No geographic distribution, map or images yet.
- Windows and Linux builds are verified by CI only. The app window has been tested by hand on macOS
  (Apple Silicon) only.
- HIV-1 shows no linked diseases, because Wikidata attaches them to a different taxon. The app does
  not borrow them.
