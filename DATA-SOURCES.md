# Data sources

Every source PathogenExplorer uses: what it supplies, the exact endpoints, its licence or terms, the
attribution it asks for, and how politely we call it. The in-app **About** page shows the same list.

- **Accessed:** endpoints and terms were checked live on **2026-11-30**. The whole test set was
  re-checked live the same day (Phase 7 smoke test and spot-check).
- **Quotes:** short quotes from each provider's terms, linked so you can read the full text.
- **Kind:**
  - *curated*: an expert body maintains it.
  - *crowd-sourced*: anyone can edit it.

  The app badges every value with its kind.
- **No API keys.** Nothing here needs an account or a paid service.

## Built into the app

Profiles for the curated organisms are gathered from the sources below with `tools/builddata` and
shipped inside the app, with the same provenance (source, record ID, link, fetch date, licence) on
every value. The gather date is shown on each profile and on the About page; the report is in
`docs/verification/`. Redistribution relies on each licence below: NCBI (no restrictions), Wikidata
(CC0), Wikipedia extracts (CC BY-SA 4.0, unmodified, linked), MedlinePlus summaries (public domain,
credited) and BacDive (CC BY 4.0, credited).

## Summary

| Source | Host the app calls | Our rate limit | Published limit | Cached for | Licence | Kind |
|---|---|---|---|---|---|---|
| NCBI Datasets v2 (taxonomy + genome) | `api.ncbi.nlm.nih.gov` | 3 req/s | 5 req/s without a key | 30 days | No NCBI restrictions (see below) | curated |
| Wikidata Query Service | `query.wikidata.org` | 1 query / 2 s, one at a time | 60 s of query time per minute per client | 7 days | CC0 1.0 | crowd-sourced |
| Wikipedia REST (English) | `en.wikipedia.org` | 1 req/s | none fixed; returns 429 when busy | 7 days | CC BY-SA 4.0 | crowd-sourced |
| MedlinePlus Connect (NLM) | `connect.medlineplus.gov` | 1 req/s | 100 req/min per IP | 30 days | Public domain (summaries) | curated |
| BacDive API v2 (DSMZ) | `api.bacdive.dsmz.de` | 1 req/s | none published | 90 days | CC BY 4.0 | curated |
| CDC, WHO | never called (link-out only) | — | — | — | Not open for reuse | curated |

Every call goes through one network layer (`internal/netlayer`) that:
- allows only the five hosts above, over HTTPS only;
- caps response sizes;
- obeys `Retry-After` and backs off with jitter;
- sends a generic User-Agent with no personal data.

If a source is down, the app shows the cached copy and marks it "stale". See
[docs/SECURITY.md](docs/SECURITY.md) and [ALGORITHMS.md §7](ALGORITHMS.md).

---

## NCBI Datasets v2 (National Center for Biotechnology Information)

- **Base URL:** `https://api.ncbi.nlm.nih.gov/datasets/v2/`
- **Endpoints:**
  - `taxonomy/taxon/{id or name}/dataset_report`: names, rank, lineage, parents, merged IDs.
  - `taxonomy/taxon/{id}/name_report`: synonyms and common names.
  - `taxonomy/taxon_suggest/{query}`: the "All organisms (NCBI)" search group.
  - `genome/taxon/{id}/dataset_report?filters.reference_only=true` (cellular organisms) or
    `?filters.assembly_source=refseq` (viruses): assembly accession, level, total length, GC counts,
    chromosome and organelle counts.
  - `genome/taxon/{id}/dataset_report?filters.assembly_level=…&page_size=1`: assembly counts by
    level.
- **Used for:** the identity of every organism (the taxon ID, NCBI's number for an organism group),
  names, synonyms, lineage, rank, and genome size and GC%.
- **Terms:** NCBI says it "places no restrictions on the use or distribution of the data". It also
  notes that some submitters may claim rights.
  ([NCBI policies](https://www.ncbi.nlm.nih.gov/home/about/policies/))
- **Attribution:** NLM asks for appropriate acknowledgment. The app shows "NCBI Taxonomy" or "NCBI
  Datasets" with the record ID and a link on every value.
- **Rate limit:** 5 req/s published (10 with a key). The app uses **3 req/s** with no key.

## Wikidata Query Service

- **Base URL:** `https://query.wikidata.org/sparql`. Fixed SPARQL queries sent as POST; the taxon ID
  is the only parameter and is validated as digits.
- **Properties used:**

  | Property | Meaning |
  |---|---|
  | P685 | NCBI taxonomy ID: the join key |
  | P828 | Has cause: the diseases an organism causes |
  | P2975 | Has host |
  | P1060 | Transmission process |
  | P927 | Anatomical location |
  | P1924 | Vaccine for |
  | P4229 | ICD-10-CM code: the join key to MedlinePlus |
  | P2597 | Gram stain |
  | P2386, P2043 | Diameter, length |
  | P225 | Taxon name: the fallback label when an item has no English label |

  **P2176** (drug used for treatment) is deliberately **not** used. It mixes trial candidates with
  approved drugs.
- **Used for:** links from organism to disease, host, transmission route, body site and vaccine, and
  to ICD codes.
- **Licence:** CC0. The structured data "is available under the Creative Commons CC0 License".
  ([Wikidata:Copyright](https://www.wikidata.org/wiki/Wikidata:Copyright))
- **Attribution:** not required. The app credits Wikidata on every value, with the item ID and a
  link.
- **Rate limit:** 60 s of query processing per 60 s per client (user agent + IP), with a 60 s query
  deadline ([WDQS usage policy](https://www.mediawiki.org/wiki/Wikidata_Query_Service/User_Manual#Query_limits)).
  The app sends at most **1 query every 2 s**, one at a time.

## Wikipedia REST API (English)

- **Base URL:** `https://en.wikipedia.org/api/rest_v1/`
- **Endpoint:** `page/summary/{title}`. The title comes from the Wikidata item's English sitelink,
  and the response's `wikibase_item` must match that item.
- **Used for:** the short summary on the Overview tab, shown **unmodified**.
- **Licence:** CC BY-SA 4.0.
  ([Reusing Wikipedia content](https://en.wikipedia.org/wiki/Wikipedia:Reusing_Wikipedia_content))
- **Attribution:** "From Wikipedia, licensed CC BY-SA 4.0", with links to the article (and its
  revision) and to the licence. The text is never edited, so share-alike covers that extract only,
  not the app's code.
- **Rate limit:** no fixed number, but Wikimedia returns 429 to fast clients (seen in Phase 1). The
  app sends **1 req/s** and obeys `Retry-After`.

## MedlinePlus Connect (U.S. National Library of Medicine)

- **Endpoint:**
  `https://connect.medlineplus.gov/service?mainSearchCriteria.v.cs=2.16.840.1.113883.6.90&mainSearchCriteria.v.c={ICD-10-CM}&knowledgeResponseType=application/json`
- **Used for:** the patient-level disease page link and its first summary paragraph. On the
  Treatment tab it supplies a section heading plus, only if it passes the safety filter, one short
  sentence. Anything with numbers, doses, durations or frequencies is dropped.
- **Licence:** health-topic summaries are U.S. government works in the public domain. The MedlinePlus
  logo is not used.
  ([Using MedlinePlus content](https://medlineplus.gov/about/using/usingcontent/))
- **Attribution:** "Courtesy of MedlinePlus from the National Library of Medicine."
- **Rate limit:** "no more than 100 requests per minute per IP address". Exceeding it blocks the
  client for 300 s. The app sends **1 req/s**.

## BacDive API v2 (DSMZ, Leibniz Institute)

- **Base URL:** `https://api.bacdive.dsmz.de/v2/`
- **Endpoints:**
  - `culturecollectionno/{DSM number}`: the type strain number comes from NCBI.
  - `fetch/{BacDive ID}`.
- **Used for:** Gram stain, cell shape and motility of a bacterial species' **type strain** (the
  reference strain a species name is based on). A record is accepted only if it says "type strain:
  yes" and lists the same NCBI taxon ID at species level.
- **Licence:** CC BY 4.0. Since February 2026, no account is required.
  ([BacDive about](https://bacdive.dsmz.de/about))
- **Attribution:** "BacDive, DSMZ", with the strain record ID and a link, on every value.
- **Rate limit:** none published. The app sends **1 req/s** and caches records for 90 days (they are
  large and rarely change).

## Link-out only

The app never downloads these. It opens them in your browser through an allowlisted opener.

| Site | Why link-out only |
|---|---|
| CDC (`www.cdc.gov`) | CDC's syndication terms do not allow redistributing its content |
| WHO (`www.who.int`) | Publications are CC BY-NC-SA 3.0 IGO; fact-sheet text has no open licence |
| MedlinePlus pages, NCBI, Wikidata, Wikipedia, BacDive web pages, ViralZone | The original pages behind every value shown |

## Bundled data

`data/seed-pathogens.json` is the curated starting list of 145 organisms. It's built by
`tools/buildseed` from six public lists (WHO and CDC priority, epidemic and notifiable lists) and
resolved through NCBI. Its sources and citations are in [data/NOTICE.md](data/NOTICE.md).

## What is not used, and why

- **Geography.** No open source gives verified distributions. GBIF reflects where people sampled,
  not where the organism lives. So regions are always "not available".
- **Images.** Licences vary per file. Images are a stretch feature.
- **Drug lists.** Wikidata P2176 is unsafe next to treatment content (see above).
- **SNOMED CT lookup** for MedlinePlus. Measured gain: 1 extra disease out of 48. Skipped.
