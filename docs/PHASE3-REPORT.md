# Phase 3 report: data layer, resolve, merge, search, seed

Commits `0180915` and `0e8891b` (2026-11-30 / 12-01).

## What was built

- **Source clients:**
  - NCBI taxonomy and genome;
  - Wikidata: two fixed UNION queries, where the only inserted values are numeric taxon IDs;
  - Wikipedia: reached through the sitelink, with a `wikibase_item` check;
  - MedlinePlus: `x/net/html` turns HTML into safe text;
  - BacDive: joined through the type strain, verified by NCBI ID.

  Schema drift is written to a local diagnostics log.
- **`model`:** `TaxonID` can only be created by parsing (a repo-wide AST test enforces this);
  `Sourced[T]`; profile structs; per-group coverage field list.
- **`resolve`:** never a silent first hit. Merged IDs are explicit, deleted IDs are explained, and
  renamed names resolve.
- **`merge`:**
  - conflicts are recorded instead of picking a winner;
  - ancestor data is labeled with its rank;
  - coverage is computed;
  - treatment safety comes from the `internal/safety` filters.
- **`search`** (from scratch): normalization, a bounded optimal-string-alignment edit distance, tiered
  ranking with explanations.
- **`tools/buildseed`** (Go): 145 organisms, 190 list memberships, with an evidence check for every
  disease→organism mapping.
- **Fixtures:** re-recorded by running the real code: 233 requests → 220 files, live on 2026-12-01
  between 01:48 and 01:50 UTC.

## Results

| Check | Result |
|---|---|
| `go test -race ./...` (16 packages) | ran and passed |
| Coverage across packages (statement-weighted) | **85.1% total**. merge 98.1%, search 95.8%, netlayer 85.3%, resolve 85.3%, cache 83.2% |
| Contract tests | all 220 fixtures parse; broken copies → `ErrSchema`; unknown fields ignored |
| Whole test set from fixtures | 19/19 build with complete provenance, 0 section errors; deleted ID fails as designed |
| SPARQL safety | hostile strings rejected; queries match their templates exactly |
| golangci-lint, gofmt, go vet, govulncheck | ran and passed / no vulnerabilities |

## Coverage of the test set (fields filled / applicable)

| Organism | Coverage |
|---|---|
| *E. coli* | 12/19 |
| *S. aureus* | 12/19 |
| *M. tuberculosis* | 10/19 |
| *C. difficile* | 7/19 |
| SARS-CoV-2 | 13/17 |
| Influenza A | 10/17 |
| HIV-1 | 9/17 |
| HSV-1 | 11/17 |
| *Norovirus* | 10/17 |
| *C. albicans* | 9/16 |
| *A. fumigatus* | 7/16 |
| *Candidozyma auris* | 6/16 |
| *P. falciparum* | 12/16 |
| *T. gondii* | 8/16 |
| *A. lumbricoides* | 9/16 |
| *T. solium* | 10/16 |
| *B. subtilis* | 10/19 |
| *D. fragilis* | 4/16 |

## Findings

- **7 renames** found by the seed builder, e.g. *Haemophilus ducreyi* → *Pseudactinobacillus ducreyi*.
- **Homonyms:** "Plasmodium" and "Leishmania" are each both a genus and a subgenus. The input now
  states the intended rank instead of the builder guessing.
- **NCBI format:** `informal_names` is a list of plain strings, not objects. The parser was fixed.
- **Typo handling:** a misspelled query ranks the right organism first but stays "ambiguous", by
  design.
- **Housekeeping:** two stray macOS duplicate files (`Info 2.plist`) were committed, then removed and
  ignored.
