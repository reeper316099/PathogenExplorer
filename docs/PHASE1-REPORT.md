# Phase 1 report: data source verification

All findings below come from live requests made on 2026-11-30 from macOS (Apple M2), unless marked
otherwise. "Lead" = something from the original prompt; where reality differed, it says so.

## 1. Sources at a glance

| Source | Base URL / endpoints used | Key fields | Rate limit (published) | Our limit | Terms (key sentence) | Kind | Allowlist host |
|---|---|---|---|---|---|---|---|
| NCBI Datasets v2 (taxonomy) | `/datasets/v2/taxonomy/taxon/{id or name}/dataset_report`, `/name_report`, `/taxon_suggest/{q}` | `tax_id`, `rank` (**optional**), `current_scientific_name.name`, `classification.{domain,kingdom,phylum,…,species}`, `parents[]`, `secondary_tax_ids[]`, `counts[]`, `genomic_moltype`; names: `homotypic_synonyms`, `heterotypic_synonyms`, `other_common_names`, `curator_common_name` | "By default, this rate limit is set at 5 requests per second (rps). API keys … 10 rps." Response header `x-ratelimit-limit: 5`. **Prompt said 3; reality is 5.** | 3 req/s | NCBI: "NCBI itself places no restrictions on the use or distribution of the data … some submitters … may claim patent, copyright, or other intellectual property rights." NLM asks that "NLM be given appropriate acknowledgment." | curated | `api.ncbi.nlm.nih.gov` |
| NCBI Datasets v2 (genome) | `/genome/taxon/{id}/dataset_report?filters.reference_only=true` (cellular), `?filters.assembly_source=refseq` (viruses), `?filters.assembly_level=X&page_size=1&returned_content=ASSM_ACC` (counts) | `accession`, `assembly_info.refseq_category`, `assembly_info.assembly_level`, `assembly_stats.total_sequence_length` (string), `gc_count`, `atgc_count`, `gc_percent` (rounded to 0.5), `total_number_of_chromosomes`, `organism.organism_name` | same | 3 req/s shared with taxonomy | same | curated | same |
| Wikidata Query Service | `POST https://query.wikidata.org/sparql` | see property table below | "One client (user agent + IP) is allowed 60 seconds of processing time each 60 seconds"; 60 s hard query deadline; 30 error queries/min | 1 query / 2 s, 1 in flight | "All structured data from the main, Property, Lexeme, and EntitySchema namespaces is available under the Creative Commons CC0 License" | crowdsourced | `query.wikidata.org` |
| Wikipedia REST | `GET https://en.wikipedia.org/api/rest_v1/page/summary/{title}` | `title`, `extract`, `wikibase_item`, `revision`, `timestamp`, `content_urls.desktop.page` | Wikimedia UA policy: "Scripts should use an informative User-Agent string with contact information, or they may be blocked without notice." We got **HTTP 429 (Retry-After: 6)** after ~10 requests in 3 s. | 1 req/s per Wikimedia host | CC BY-SA 4.0: credit via "a hyperlink … or URL to the page", plus a licence notice and link; modified text must be marked and shared alike | crowdsourced | `en.wikipedia.org` |
| MedlinePlus Connect (NLM) | `GET https://connect.medlineplus.gov/service?mainSearchCriteria.v.cs=2.16.840.1.113883.6.90&mainSearchCriteria.v.c={ICD-10-CM}&knowledgeResponseType=application/json` | `feed.entry[].title._value`, `.link[0].href`, `.summary._value` (HTML), `feed.updated`, `feed.author` | "no more than 100 requests per minute per IP address … service will not be restored for 300 seconds" | 1 req/s | Health-topic summaries are public domain; "Please acknowledge MedlinePlus … 'Courtesy of MedlinePlus from the National Library of Medicine'". No logo. | curated | `connect.medlineplus.gov` |
| BacDive (DSMZ) API v2 | `GET https://api.bacdive.dsmz.de/v2/culturecollectionno/{ccno}`, `/v2/fetch/{id}` | `General."NCBI tax id"` (**object or list**), `Name and taxonomic classification."type strain"`, `Morphology."cell morphology".{gram stain, cell shape, motility}` | none published | 1 req/s | "This work is licensed under a Creative Commons Attribution 4.0 International License." **Lead said an account might be required; since Feb 2026 "registration … is not required anymore".** | curated | `api.bacdive.dsmz.de` |

Link-out only (never fetched by the app; opened in the user's browser through the allowlisted opener):
`medlineplus.gov`, `www.cdc.gov`, `www.who.int`, `www.ncbi.nlm.nih.gov`, `www.wikidata.org`, `en.wikipedia.org`, `bacdive.dsmz.de`, `viralzone.expasy.org`.

### Wikidata property IDs (verified by `wbsearchentities`, not memory)

| Use | Property | Direction |
|---|---|---|
| Link to NCBI | P685 NCBI taxonomy ID | item → string |
| Host | P2975 has host | organism → host |
| Transmission | P1060 disease transmission process | organism or disease → route |
| Diseases caused | P828 has cause | **disease → organism** (inverse lookup) |
| Body site | P927 anatomical location | disease → site |
| Vaccine | P1924 vaccine for | vaccine → disease |
| ICD-10-CM (for MedlinePlus) | P4229 | disease → code |
| MedlinePlus ID | P604 | disease → id |
| Gram stain | P2597 | organism → value |
| Size | P2386 diameter, P2043 length (with units via `psv:`) | organism → quantity |
| Image | P18 | organism → Commons file |
| Range | P9714 taxon range | **0 of 19 test organisms have it** |
| Drug used for treatment | P2176 | **not used** (see §4) |

## 2. Test set (resolved live)

| Group | Organism | Taxon ID | NCBI rank | Notes |
|---|---|---|---|---|
| Bacteria | *Escherichia coli* | 562 | species | 439,084 assemblies; 2 reference genomes (K-12 MG1655, O157:H7 Sakai) → many-strains case |
| | *Staphylococcus aureus* | 1280 | species | |
| | *Mycobacterium tuberculosis* | 1773 | species | |
| | *Clostridioides difficile* | 1496 | species | **renamed**: synonyms *Clostridium difficile*, "*Peptoclostridium difficile*" |
| Viruses | SARS-CoV-2 | 2697049 | **no rank** | sits under species *Betacoronavirus pandemicum* (3418604) |
| | Influenza A virus | 11320 | no rank | 7 RefSeq assemblies (different strains), 8 segments each |
| | HIV-1 | 11676 | no rank | under species *Lentivirus humimdef1* |
| | Human alphaherpesvirus 1 (DNA virus) | 10298 | no rank | under *Simplexvirus humanalpha1* |
| | *Norovirus* (genus-only record) | 142786 | genus | 21 RefSeq assemblies across genogroups |
| Fungi | *Candida albicans* | 5476 | species | yeast |
| | *Aspergillus fumigatus* | 746128 | species | mold |
| | *Candida auris* → ***Candidozyma auris*** | 498019 | species | **renamed** in NCBI; old name still resolves |
| Protozoa | *Plasmodium falciparum* | 5833 | species | |
| | *Toxoplasma gondii* | 5811 | species | **on none of our curated lists** (useful honest case) |
| Helminths | *Ascaris lumbricoides* (roundworm) | 6252 | species | reference genome is GenBank (GCA_), not RefSeq |
| | *Taenia solium* (tapeworm) | 6204 | species | GCA_ reference |
| Edge | merged ID 469598 | → 562 | | API silently returns 562; `query` echoes 469598 |
| | deleted ID 3 | — | | same error as a never-assigned ID (see §6) |
| | no assembly: *Dientamoeba fragilis* | 43352 | species | 0 assemblies |
| | ambiguous: "yeast" | — | | name lookup fails; suggest gives *S. cerevisiae*, *S. pombe*, *S. pastorianus* (no *Candida*) |
| | ambiguous: "strep" | — | | suggest lists 8 *Streptococcus* species + *Streptomyces griseus* |
| | non-pathogen: *Bacillus subtilis* | 1423 | species | not on any list |

## 3. Field-by-source coverage on the test set (19 organisms)

| Profile field | Source | Filled | Notes |
|---|---|---|---|
| Names, rank, lineage, group | NCBI | 19/19 | rank missing for 4 viruses ("no rank" shown honestly) |
| Synonyms / former names | NCBI name_report | renamed taxa yes | culture-collection "type strain" data in this response is **not displayed** (acquisition info) |
| Genome size, GC% | NCBI reference (cellular) / RefSeq (virus) | 17/19 | none for *D. fragilis*; Norovirus/Influenza have several, all shown |
| Assembly counts by level | NCBI | 18/19 | level counts sum to more than the taxonomy total; shown as NCBI reports them, with a note |
| Wikipedia summary | Wikipedia via Wikidata sitelink | 18/19 | HIV-1 item has no enwiki article |
| Diseases caused | Wikidata P828 (inverse) | 15/19 | none for *C. auris*, *C. difficile*, HIV-1, *B. subtilis* |
| Hosts | Wikidata P2975 | 6/19 | |
| Transmission | Wikidata P1060 (organism or its diseases) | 7/19 | |
| Body site | Wikidata P927 on diseases | 3/19 | |
| ICD-10-CM → MedlinePlus page | Wikidata P4229 → MedlinePlus Connect | 8/19 | Ascariasis maps only to general "Parasitic Diseases" topic (labeled as general) |
| Vaccines | Wikidata P1924 | 3/19 | SARS-CoV-2 lists 73 (includes candidates; shown as crowd-sourced) |
| Gram stain / cell shape / motility | BacDive type strain (curated); Wikidata P2597 (crowd) | BacDive 3/5 bacteria, Wikidata 4/5 | *M. tb* and *C. difficile*: no DSM type strain listed by NCBI |
| Physical size | Wikidata P2386/P2043 | 3/19 | Influenza A 100, HIV-1 135, *T. solium* 8 (units must be read) |
| Geographic regions | none suitable | 0/19 | see §4 |
| Images | Commons via P18 | 18/19 | mixed licences, HTML credit fields |

**Biggest honest gap:** HIV-1. Its diseases hang off a different Wikidata item ("HIV", NCBI 12721).
NCBI does not list 12721 as an ancestor of HIV-1, so the "cross-reference by ID only" rule finds no
diseases for HIV-1. The app will show "not available" and a MedlinePlus HIV link-out, not borrow data
from a sibling taxon.

## 4. Recommendations

- **Size / structure.** Use BacDive for Gram stain, cell shape and motility (curated, CC BY 4.0). Join
  through the type strain numbers NCBI publishes. Accept a BacDive record only if its `NCBI tax id`
  matches the profile at species level and it says `type strain: yes`. Use Wikidata P2386/P2043 for
  sizes, labeled crowd-sourced, with units. ViralZone is CC BY 4.0 but has no API, so it's link-out
  only. Everything else is "not available". Never display BacDive's culture, growth, isolation or
  safety sections.
- **Geography.** No automated region data in v1. Wikidata P9714 is empty for every test organism.
  GBIF reflects sampling effort, not distribution (*P. falciparum*'s top country is Benin because of
  one dataset), and it matches by name only. The region list will show "not available" plus CDC/WHO
  link-outs. No map.
- **Images.** Skip in v1 (stretch item). Licences are mixed per file and credits are raw HTML. Each
  image would add another rate-limited Wikimedia call and a CSP image host.
- **Text summaries.**
  - **Wikipedia**: show the REST `extract` **unmodified**, at most one paragraph. Add "From Wikipedia,
    licensed CC BY-SA 4.0" with links to the article and to the licence, and a crowd-sourced badge.
    Unchanged text plus attribution satisfies the reuse terms. Share-alike applies to the extract,
    not to the app's code.
  - **MedlinePlus**: show only the first section ("What is X?") as plain text with "Courtesy of
    MedlinePlus from the National Library of Medicine". The **treatment section is not shown as
    text**: the TB page includes durations ("four, six, or nine months"), which Rule 6 forbids. The
    Treatment tab shows the section heading as a link-out, plus its first sentence only when that
    sentence passes a strict filter (no digits, no dose, duration or frequency words). The filter
    gets dedicated tests.
  - **CDC**: link-out only. The syndication terms say "Redistribution of CDC syndicated content is
    not allowed" and the wording must not change. The syndication API still answers, but searching
    "tuberculosis" returned 0 results and the records are stale. CDC also returned 403 to automated
    clients during this work.
  - **WHO**: link-out only. Publications are CC BY-NC-SA 3.0 IGO and fact-sheet web text has no open
    licence.
- **Drugs.** Do not use Wikidata P2176. SARS-CoV-2's list mixes approved drugs with trial candidates
  (e.g. ebselen, fenretinide, prazosin). Showing it next to a treatment banner would mislead.
- **Virus host metadata** from NCBI's virus endpoint is not used. It is per-sample, mostly empty, and
  the `refseq_only` filter is ignored.

## 5. Seed list

- 145 organisms, 190 list memberships, drawn from 6 lists: WHO BPPL 2024, WHO FPPL 2022, WHO
  epidemic/pandemic R&D 2024, CDC AR Threats 2026, CDC NNDSS 2026 and WHO NTDs.
  - By group: virus 56, bacteria 47, fungus 19, helminth 13, protozoan 9, other 1 (*Sarcoptes*).
  - By rank: species 107, genus 23, no rank 10, order 2, subgenus 2, subspecies 1.
- **Method:**
  - Hand-transcribe each list from its official document (PDF text or page), keeping the exact
    "listed as" wording.
  - Resolve each organism through NCBI Datasets and store NCBI's current name and ID.
  - Where a list names a disease, keep the disease→organism mapping only if an official WHO, CDC or
    NLM page contains the organism's name, checked by fetching the page.
  - Prototype: `scratch/seed/verify.py`. Phase 3 ports it to `tools/buildseed` (Go) and documents it
    in ALGORITHMS.md.
- **Name changes found:**
  - *Borrelia burgdorferi* → *Borreliella burgdorferi*
  - *Candida auris* → *Candidozyma auris*
  - *Candida parapsilosis* → *Lodderomyces parapsilosis*
  - *Giardia intestinalis* → *Giardia duodenalis*
  - *Hepacivirus hominis* → *Orthohepacivirus hominis*
  - *Mycoplasma genitalium* → *Mycoplasmoides genitalium*
- **Typos in the WHO 2024 table:** "Enterovirus deconjucti" (correct: *deconjuncti*) and
  "Protoparvovirus carnivoran" (correct: *carnivoran1*). Both are corrected and recorded on the
  entries.
- **Mappings dropped** because no fetchable official page named the organism:
  - GAS/GBS → *S. pyogenes* / *S. agalactiae* (both lists). So **neither streptococcus is in the
    seed**. They remain searchable through NCBI.
  - Chancroid, Ebola (still listed through the WHO epidemic list), invasive pneumococcal disease
    (still on BPPL), measles, pertussis (still on CDC AR), psittacosis, streptococcal TSS, yellow
    fever (still on the WHO epidemic list), foodborne trematodiases (WHO page 404).
- *Toxoplasma gondii* and *Bacillus subtilis* are on no list. The app will say so plainly.

## 6. Identity, merge and coverage rules (to go into ALGORITHMS.md)

- **Primary key:** NCBI Taxonomy ID, parsed into a `TaxonID` type (digits only, 1–10 chars).
- **Merged IDs:** if the requested ID differs from the returned `tax_id`, it's a merge. The profile
  says "Taxon 469598 was merged into 562 (Escherichia coli)". `secondary_tax_ids` gives the reverse
  view.
- **Deleted IDs:** the API answers a deleted ID (3) exactly like one that never existed. The bundled
  deleted list (`delnodes.dmp`) is 7.5 MB, too big for "one small bundled file". So the message
  reads: "No current NCBI record for 3 — it may have been deleted or never assigned."
- **Cross-references, never names:** Wikidata items are matched by P685 = taxon ID. Wikipedia is
  reached by that item's sitelink, and the summary's `wikibase_item` must match the item. BacDive
  must report the same NCBI ID at species level. MedlinePlus is reached through a disease's
  ICD-10-CM code (P4229).
- **Rank:** every value records the taxon ID it came from. Data from an ancestor (for example genus)
  is labeled "known at genus level (*Candida*)". Data from a descendant is never pulled up.
  Sibling or "related" taxa are never used (the HIV case).
- **Conflicts:** when two sources give different values for one field (for example Gram stain from
  BacDive and from Wikidata), both are kept in `conflicts[]` with their sources. Nothing is
  auto-picked. The UI shows both.
- **Coverage:** filled ÷ applicable, per group. The field list per group goes in ALGORITHMS.md (for
  example Gram stain applies to bacteria only, and virion size to viruses only).

## 7. Search (1J)

- NCBI exact lookups accept scientific names and synonyms ("Candida auris" works) but not common
  names ("yeast" fails).
- `taxon_suggest` matches prefixes across all life, and its ranking is unusable for pathogens:
  "e. coli" returns phages first and "flu" returns *Flustra*.
- **Plan:** fuzzy-rank locally over seed names, synonyms and cached names. Show NCBI suggest results
  in a separate, clearly labeled "All organisms (NCBI)" group. Never auto-pick.

## 8. Tooling and versions

| Item | Choice | How verified |
|---|---|---|
| Go | 1.27.4 | `go version` |
| Wails | **v3.1.0** (stable; released 2026-11-01; v3.0.0 stable 2026-10-26) | `gh release list`: `isPrerelease=false`. Bindings generate typed TS **including generics** (`Sourced<T>`), tested in `scratch/v3probe`. `wails3 doctor`: "No issues found". |
| x/time | v0.16.0 | `go list -m -versions` |
| rapid (property tests) | v1.3.0 | same |
| golangci-lint | v2.15.0 (not installed yet) | same |
| govulncheck (x/vuln) | v1.10.0 (not installed yet) | same |
| TypeScript | **6.0.3**, not 7.0.2 | typescript-eslint 8.74.0 requires `typescript <6.1.0` |
| vite / vitest / zod / chart.js | 8.4.0 / 5.1.2 / 4.6.7 / 4.6.2 | `npm view` |
| eslint / typescript-eslint / prettier | 10.16.0 / 8.74.0 / 3.10.1 | same |
| fast-check / @playwright/test | 4.11.0 / 1.65.1 | same |
| Node | 22.15.1 (vite needs ≥22.12) | `node -v` |

**Why Wails v3:** it's stable now, its generated bindings keep Go generics, and v3 is where
development happens. v2.17.1 is still maintained and is the fallback. Risk: v3 has been stable for
only about five weeks.

**E2E:** no WebDriver-style driver exists for Wails webviews (as expected). Playwright will run
against the Vite dev server with the bindings swapped for a test double.

**Can only be verified in CI or on your machine:** Windows and Linux builds, WebView2 and WebKitGTK
rendering, and installers.

## 9. Differences from the prompt

1. NCBI's default limit is 5 req/s, not 3. We still use 3.
2. BacDive needs no account since February 2026, so it's usable.
3. Wails v3 is stable (v3.1.0). Using it isn't a pre-release decision.
4. TypeScript 7 is out, but the lint toolchain only supports up to 6.0, so we pin 6.0.3.
5. A CDC AR Threats Report 2026 exists and replaces 2019/2022 as "current".
6. Viruses in NCBI are mostly "no rank" records below binomial ICTV species. The UI must explain this.
7. NCBI returns "not found" errors as HTTP 200 with an `errors` array, not as 404s.
8. `gc_percent` is rounded to the nearest 0.5. We compute GC% as `gc_count / atgc_count` and label
   it "derived from NCBI counts".

## 10. Fixtures (1L)

- `go run ./tools/recordfixtures` recorded **117 live fixtures** on 2026-11-30 (4.9 MB) into
  `testdata/fixtures/api/`. Every one is labeled `live: true` with URL, parameters, time, status
  and latency. Run result: **ran and passed** (exit 0, 0 failures). The only non-200 response is
  the deliberate Wikipedia 404 test.
- **Finding:** the single combined Wikidata profile query returned exactly 2,000 rows for
  SARS-CoV-2. The joins multiply (diseases × vaccines × sites), so the result was cut off at the
  LIMIT. The app will use several small fixed queries instead (organism facts; diseases with codes;
  vaccines per disease) and will treat a result that reaches its limit as "truncated", never as
  complete.
- Latencies: NCBI 0.25–1.1 s; Wikidata 0.1–4.3 s per organism; MedlinePlus 0.1–0.4 s; BacDive
  0.7–1.0 s (records are large, up to 566 KB, so the app will cache them for a long time).
