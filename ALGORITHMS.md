# Algorithms and rules

This file explains every rule that decides what PathogenExplorer shows. Each section names the Go
package that implements it and the tests that check it.

## 1. Identity: resolving what the user typed (`internal/resolve`)

**Key idea:** the NCBI Taxonomy ID (NCBI's number for an organism group) is the only identity. Names
are only ways to find that number.

- **Digits only** (`562`): look the ID up with NCBI Datasets.
  - *Found* → one candidate.
  - *Merged*: NCBI quietly returns a different ID. We compare the requested and returned IDs and
    say so: "Taxon ID 469598 was merged into 562 (Escherichia coli)".
  - *Missing*: NCBI answers a deleted ID exactly like one that never existed. We say: "no current
    record — it may have been deleted or never assigned; NCBI's API does not distinguish these".
- **Text**: candidates are collected from three origins and kept labeled:
  1. the curated seed list (local fuzzy search, §4);
  2. NCBI exact lookup of a scientific name or synonym. This catches renamed organisms: "Candida
     auris" returns *Candidozyma auris* plus a note;
  3. NCBI prefix suggestions for any organism, shown in a separate "All organisms (NCBI)" group and
     never counted as exact.
- **Never a silent first hit.** The result is `unique` only when exactly one distinct taxon matched
  exactly (scientific name, synonym, common name, "E. coli"-style abbreviation, or NCBI exact
  lookup). Anything else is `ambiguous` and the disambiguation list is shown. A typo ("staphylococus
  aureus") ranks the right organism first, but it is still treated as ambiguous.
- **Homonyms** (the same name for two taxa, e.g. genus *Plasmodium* and subgenus *Plasmodium*): NCBI
  returns both, and both are listed.

Tests: `internal/profile/profile_test.go` (TestResolver), replayed from recorded fixtures.

## 2. Merging sources into one profile (`internal/merge`)

1. **Cross-references only, never names.** Wikidata items are matched by P685 = taxon ID.
   - Wikipedia is reached through that item's English sitelink, and the summary's own
     `wikibase_item` must equal the item.
   - BacDive is reached through NCBI's type-strain DSM number. The BacDive record must say "type
     strain: yes" **and** list the same NCBI taxon ID at species level.
   - MedlinePlus is reached through ICD-10-CM codes on the Wikidata disease item.
2. **Provenance on every value**: source, record ID, a URL a person can open, fetch time, kind
   (curated / crowd-sourced / derived), licence, and whether it came from cache or a stale cache.
3. **No silent winners.** If sources disagree (e.g. BacDive says Gram-negative, Wikidata says
   Gram-positive), both values stay and a `Conflict` is recorded. Values that agree after
   normalization (BacDive "negative" vs Wikidata "Gram-negative bacteria") are not a conflict.
4. **Rank.** Wikidata facts may come from the organism itself, the species it belongs to (for
   no-rank viruses and strains), or its genus.
   - For each field, the nearest taxon that has a value wins.
   - Values from farther taxa are not mixed in.
   - A value from another rank is labeled (`atRank`), e.g. "known at genus level (*Candida*)", and
     the coverage meter flags the field.
   - Family and higher are never used.
5. **Lists.** Curated-list membership comes from the seed list. Memberships of ancestors (e.g.
   *E. coli* via the order Enterobacterales) are shown with "via". Being on no list is shown plainly;
   taxonomy alone never makes something "a pathogen".
6. **Missing is not absent.** Every empty field is "not available". Lists are never null.

Tests: `internal/merge/merge_test.go` (hand-built inputs) and `internal/profile/profile_test.go`
(all 19 test organisms from fixtures).

### Genome size rule (`internal/sources/ncbigenome`)

- **Cellular organisms**: assemblies NCBI flags as reference genomes. **Viruses**: RefSeq
  assemblies, because NCBI does not flag virus reference genomes.
- All matching assemblies are shown side by side (E. coli has two: K-12 MG1655 and O157:H7 Sakai);
  none is picked as "the" genome.
- No match means genome size is "not available".
- **GC%** is derived as `gc_count ÷ atgc_count` (labeled "derived"), because NCBI's `gc_percent` is
  rounded to the nearest 0.5. Both are shown. A missing value stays empty, never 0.
- **Organelles**: NCBI Datasets' total length leaves out organelle sequences (mitochondrion,
  apicoplast). The app records `number_of_organelles` and says "excludes N organelle sequence(s)",
  so the number isn't mistaken for the full DNA content. Verified on *T. gondii*: Datasets' total
  differs from E-utilities' total by exactly the 34,996 bp apicoplast.

### Wikidata labels

An item without an English label is never shown as a bare Q-number. The app uses its taxon name
(P225, a language-independent scientific name) when it has one. Otherwise it shows "Wikidata item
Q… (no English label)". Found in the Phase 7 spot-check: *Homo sapiens* (Q15978631) had no English
label.

## 3. Coverage meter (`internal/model/coverage.go`, `merge.Coverage`)

coverage = filled ÷ applicable. A field that does not apply to the group is left out of both
numbers. "Regions" always counts as not available in v1 because no verified open source exists.

| Field | Applies to |
|---|---|
| Scientific name, lineage, common names, synonyms, encyclopedia summary | all |
| Genome size and GC, assembly counts | all |
| Genome type (DNA/RNA) | viruses |
| Gram stain, cell shape, motility | bacteria |
| Physical size | all |
| Diseases, hosts, transmission, body sites, regions, patient-information page | all |
| Treatment summary, vaccines | all |

Totals: bacteria 19, viruses 17, fungi, protozoa, helminths and other 16.

**Groups** (from NCBI's classification, `ncbitax.GroupOf`):
- domain Bacteria → bacteria
- root "Viruses" → virus
- kingdom Fungi → fungus
- kingdom Metazoa in phylum Nematoda, Platyhelminthes or Acanthocephala → helminth
- any other eukaryote except plants → protozoan
- everything else → other

"Protozoan" and "helminth" are traditional medical groupings, not taxonomic ranks.

## 4. Search ranking and fuzzy matching (`internal/search`, written from scratch)

**Normalization** (`Normalize`):
- lower case;
- accents folded with a hand-written table (é → e, ß → ss, æ → ae) and combining marks dropped;
- quotes and apostrophes removed ("baker's" → "bakers");
- other punctuation becomes a space ("E. coli" → "e coli");
- spaces collapsed.

A property test checks it is idempotent: normalizing twice gives the same result as once.

**Aliases:**
- the scientific name, NCBI synonyms and NCBI common names;
- for two-word names, the abbreviation "e coli".

**Tiers, best first:**
1. exact scientific name
2. exact synonym, common name or abbreviation
3. scientific name starts with the query
4. another name starts with the query
5. a later word starts with the query ("aureus")
6. close spelling

**Typo tolerance:** optimal-string-alignment Damerau–Levenshtein distance, which counts insertions,
deletions, substitutions and swaps of neighboring letters. It uses dynamic programming with three
rows and stops early once a whole row exceeds the cutoff. The query is compared with the whole name,
with the name cut to the query's length (catches misspelled prefixes), and with each word. Maximum
distance: 0 for 1–3 letters, 1 for 4–7, 2 for 8 or more.

**Tie-breaking** is fully deterministic:
1. tier
2. edit distance
3. more curated lists
4. shorter matched name
5. scientific name
6. taxon ID

**"Why this order?"**: each hit carries a sentence such as "Close spelling: 1 letter different from
'Staphylococcus aureus'; on 3 curated lists".

**Property tests:**
- an exact name always ranks first;
- the order does not depend on input order;
- the distance is symmetric, zero only for equal strings, and the cutoff is exact.

## 5. Seed list generation (`tools/buildseed`, data in `data/seed-pathogens.json`)

1. `tools/buildseed/sources.json` holds hand-transcribed rows from six official lists: list ID,
   tier, exact "listed as" text, the NCBI name, and, for lists that name diseases, the official
   evidence page(s) and the term that names the organism.
2. `go run ./tools/buildseed` (live network):
   - resolves every name through NCBI. Homonyms are resolved only with an explicit `expectRank`
     in the input.
   - adds NCBI synonyms and common names;
   - fetches each evidence page and keeps a disease→organism mapping only if the page contains the
     term;
   - validates the result and writes the file.
3. The build of 2026-11-30 produced 145 organisms and 190 list memberships. It found:
   - 7 renames, e.g. *Candida auris* → *Candidozyma auris*, *Haemophilus ducreyi* →
     *Pseudactinobacillus ducreyi*;
   - 2 spelling errors in the WHO 2024 table;
   - 14 dropped mappings with no verifiable page (including group A/B streptococci).

   See `data/NOTICE.md`.

Tests: `internal/seed/seed_test.go`.

## 6. Treatment-content safety (`internal/safety`)

- A treatment summary is the **first sentence** of a named source's treatment section (MedlinePlus).
  It is shown only if it contains **no digits, no number words, and no dose, duration, frequency or
  administration words** (mg, tablet, daily, weeks, course, regimen, …). Otherwise only the link-out
  is shown.
- Any other paragraph from a health source is dropped if it talks about treatment **and** contains a
  number or such a word. This catches regimens hiding in overview text.
- Broad topics (e.g. "Parasitic Diseases") never supply treatment text.
- The profile's `treatment.bannerRequired` is always true. Tests assert that every summary has a
  source, URL and date, including on all 19 real profiles.
- Wikidata's "drug used for treatment" (P2176) is never queried. It mixes trial candidates with
  approved drugs.

## 7. Network politeness and caching (`internal/netlayer`, `internal/cache`, `internal/fetch`)

**Allowlist:** exact hostnames, https only, GET (POST only for Wikidata SPARQL), only `Accept` and
`Content-Type` headers. Redirects are re-validated.

**Token bucket per host:** each host gets "tokens" at a fixed rate, and a request spends one. The
rates sit below each published limit:

| Host | Our rate | Published limit |
|---|---|---|
| NCBI | 3/s | 5/s |
| Wikidata | 1 query / 2 s | 60 s of query time per minute |
| Wikipedia | 1/s | none published; got 429s at ~3/s |
| MedlinePlus | 1/s | 100/min |
| BacDive | 1/s | none published |

**Priority:** requests for what the user is looking at go before background prefetches of the same
host.

**Dedupe:** identical requests in flight share one network call. It is cancelled only when the last
waiting caller gives up.

**Retry:** exponential backoff with "full jitter" (a random wait up to 0.5 s, 1 s, 2 s … capped at
8 s), at most 4 attempts. A server's Retry-After is honored and pauses the whole host. If it asks
for more than 30 s, the user sees "rate limited" instead of waiting.

**Cache:**
- one file per request (SHA-256 key), written atomically and checked against a SHA-256 of the body
  on every read; corrupt files are deleted;
- 200 MB cap, least-recently-used eviction;
- per-source TTLs: NCBI 30 d, Wikidata 7 d, Wikipedia 7 d, MedlinePlus 30 d, BacDive 90 d;
- offline, stale entries are served and labeled "showing data from N days ago". A real "not found"
  is never hidden behind stale data.

**Saved organisms and their size (the dashboard).**
- Every profile build runs with the organism's taxon ID as a *tag*. Each cache entry it reads or
  writes gets that tag, kept in `tags.json` next to the entries.
- An organism's size is the sum of its tagged entries. An entry with several tags (a response
  two organisms use) is counted for each and reported as **shared**.
- **Out of date** = at least one tagged entry is past its source's TTL. Nothing is refreshed or
  deleted for age; the user presses Refresh.
- **Refresh** re-asks the network even for fresh entries. If that fails, the saved copy is kept and
  counted as "kept", never deleted.
- **Deleting** an organism removes its tag everywhere and deletes only the entries left with no tag.
- When NCBI has merged the requested ID into another, the tags move to the current ID.
- LRU eviction still applies at 200 MB; an evicted organism's card says "Not saved offline".

**Built-in data.** `tools/builddata` builds every curated organism's profile with the app's own
builder and packs them into `data/builtin.json.gz`, embedded in the program.
- An organism with a failed section after four tries is left out (fetched live instead) and listed
  in the gather report. The loader refuses a pack containing a failed section.
- A built-in profile is returned as is: no network, no cache, no expiry. Nothing writes to it.
- Search: an exact match (ID, name, synonym, common name) on a built-in organism asks NCBI nothing.
  Otherwise NCBI is asked, and if it can't be reached the curated matches are shown with a note.

**Current data checks.** One source at a time, only when asked, through the same merge and safety
rules. The facts that source supplies are compared as sets with the built-in ones ("same" or
"differs" per field). Any failed request, or only a saved copy being available, makes the check
"failed", so a network problem is never shown as removed data. The last successful result is kept.

**Folders.** Labels, not containers: an organism can be in several or none (then it is shown at the
top level). Nesting is limited to 6 levels; a folder can't move into itself; sibling names are
unique ignoring case. "Delete folder only" moves subfolders up a level and keeps every organism
(renaming a subfolder to "Name (2)" if it clashes). "Delete folder and everything inside" removes
the subtree and the organisms filed in it **and nowhere else**, listing them first.

## 8. Lineage tree (`internal/browse`, `frontend/src/ui/treeLayout.ts`, written from scratch)

**Data.**
- Each curated-list entry stores NCBI's major-rank lineage (seed schema v3).
- `browse.Tree` merges those paths into a trie keyed by taxon ID: paths that share a prefix share
  nodes. The root is a virtual "All organisms in the curated list" node.
- Each node counts the curated organisms at or below it. Children are sorted by name, then by ID.

**Layout** (a left-to-right dendrogram):
- x = depth × 200 px.
- Visible leaves get one row each, in tree order: y = row × 30 px.
- A parent is centered between its first and last visible child.
- One post-order walk computes it, so the cost grows linearly with the number of nodes.
- Collapsing a node hides its subtree, turning it into a leaf.

**Property tests:** no two visible nodes share a position; every parent lies within its children's
vertical span; x always equals depth × dx; the layout is deterministic.

**Interaction:**
- ARIA tree pattern: Up/Down move through visible nodes, Right expands or goes to the child, Left
  collapses or goes to the parent, Enter opens a curated organism's profile, Home/End jump.
- Ctrl/⌘ + wheel zooms, and dragging the background pans.
- A nested-list text fallback shows the same data.

## 9. Exports (`internal/export`, `internal/compare`)

- **JSON:** the full profile with every provenance record, plus metadata: app version, export time,
  the licence notice and the citation.
- **CSV (comparison):**
  - the first row holds metadata: app version, time, both organisms, and every source;
  - then a header row, then one row per field;
  - cells starting with `= + - @`, tab or carriage return get an apostrophe prefix (formula-injection
    guard).
- **Citation:** organism and taxon ID, app version and date, then each source with its licence and
  earliest access date.
- **PDF:** the UI builds a print-only document with every tab, the treatment banner and the citation.
  Collapsed sections are opened, and link URLs are printed. `Window.Print()` then opens the OS print
  dialog, and its "Save as PDF" writes the file.
- **Files:** every export goes through the native save dialog, gets the right extension, and is
  capped at 5 MB.
