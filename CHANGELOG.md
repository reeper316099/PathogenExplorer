# Changelog

All notable changes to PathogenExplorer. Versions follow [Semantic Versioning](https://semver.org/).

## [0.3.0]

### What's new

- **The data ships with the app.** Profiles for the curated organisms were gathered from the five
  sources and built in. They open instantly, work offline from the very first launch, and can't be
  rate limited. Each one says when its data was gathered, and it never changes by itself.
- **Current data tab.** A sixth tab with one card per source. Press **Check now** on the ones you
  care about (or **Check all sources**) to see what that source says today, side by side with the
  built-in values. Nothing is fetched until you ask, and **the built-in data is never overwritten**.
  If a source can't be reached, the card says so; it never reports that data was removed.
- **Search works offline** for built-in organisms.

### Fixes

- **MedlinePlus pages were lost for some diseases** (for example botulism and pink eye). When
  MedlinePlus also listed a related page on another NIH site, the app rejected the whole answer.

### Good to know

- Built-in data ages. New gathers arrive with new versions of the app.
- Organisms outside the built-in set are looked up live, as before.
- Dashboard cards for built-in organisms offer **Current data** instead of Refresh.

## [0.2.0]

### What's new

- **My organisms: a dashboard of everything you've opened.** Click the PathogenExplorer logo to get
  there. Every organism you open is saved automatically (no longer just the last 20) and shown as a
  card:
  - when you saved it, when you last opened it, and when its data was downloaded;
  - its coverage ("12 of 19 fields found");
  - **how much space its saved data uses**, including how much it shares with other organisms;
  - an **Out of date** label when a source's data has aged. Nothing is refreshed or deleted behind
    your back; you press **Refresh** when you want new data. If the network fails during a refresh,
    the saved copy is kept.
- **Folders, like a file manager.** Make folders and folders inside folders (up to 6 levels), with a
  clickable path at the top. An organism can be in several folders at once, or in none. Move things
  with **Move to…**, the **Folders…** checklist, or by **dragging** onto a folder or onto a step of
  the path.
- **Safe deleting.** Deleting an organism takes two clicks and removes its saved data, but never data
  another saved organism still uses. Deleting a folder asks first: "Delete folder only" keeps every
  organism; "Delete folder and everything inside" names the organisms it would remove.
- **Browse and Compare buttons in the header.** In 0.1.x the Browse view (groups, curated lists,
  lineage tree) had no way in from the interface, and Compare was only reachable from a profile.
- The header logo is now the app's own mark.

### Under the hood

- The cache records which saved organism used each response, in a separate index file, so sizes and
  deletes are exact.
- The saved-organisms file moves to version 2. Your existing recents and favorites are upgraded
  automatically, all at the top level.
- Three new bound methods (21 in total), each validated in Go: `GetDashboard`, `EditLibrary`,
  `RefreshOrganism`.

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
