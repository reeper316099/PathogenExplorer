# Notice for `seed-pathogens.json`

`seed-pathogens.json` contains only organism **names**, **NCBI Taxonomy IDs**, the group/rank NCBI
reports, and **which public list names each organism**. It contains no text copied from those lists
beyond the short "listed as" label (for example "Staphylococcus aureus, methicillin-resistant").
It is used only for browsing and autocomplete. Membership in a list is a fact about that list, not a
claim that every strain of the organism is dangerous.

Generated 2026-11-30. Taxon IDs were resolved live against NCBI Datasets v2 on that date.

## Lists used (cite these, not this app)

| List ID | Source | Version | Licence / terms |
|---|---|---|---|
| `who-bppl-2024` | WHO bacterial priority pathogens list, 2024. Geneva: World Health Organization; 2024. https://www.who.int/publications/i/item/9789240093461 | 2024 | CC BY-NC-SA 3.0 IGO (we reuse names and tiers only, as facts, with citation) |
| `who-fppl-2022` | WHO fungal priority pathogens list to guide research, development and public health action. Geneva: WHO; 2022. https://www.who.int/publications/i/item/9789240060241 | 2022 | CC BY-NC-SA 3.0 IGO (names and tiers only, cited) |
| `who-epidemic-2024` | Pathogens prioritization: a scientific framework for epidemic and pandemic research preparedness (Table 1). WHO; 2024. | 2024 | Names only, cited. The table does not let us tell "priority" from "prototype" pathogen for every row, so all rows are labeled "listed". |
| `cdc-ar-threats-2026` | CDC Antimicrobial Resistance Threats Report, 2026 update. https://arpsp.cdc.gov/artr/antimicrobial-resistance-threats | 2026 | U.S. government work |
| `cdc-nndss-2026` | CDC NNDSS, 2026 National Notifiable Conditions (infectious). https://ndc.services.cdc.gov/search-results-year/ | 2026 | U.S. government work |
| `who-ntd` | WHO neglected tropical diseases (Q&A list). https://www.who.int/news-room/questions-and-answers/item/neglected-tropical-diseases | accessed 2026-11-30 | Names only, cited |

## How disease names became organisms

Some lists name diseases (for example "Malaria"), not organisms. Those entries carry a
`mappingEvidence` field: the URL of an official WHO, CDC or NLM MedlinePlus page and the exact term
that page uses to name the organism. The generator fetched each page and only kept the mapping if
the term was found. Mappings that could not be verified this way were **dropped**, not guessed. They
are listed in `docs/PHASE1-REPORT.md`.

Regenerate with `go run ./tools/buildseed` (live network). The file also stores NCBI synonyms and
common names for each organism (NCBI data, used only for local search).

## Corrections

- WHO 2024 Table 1 prints "Enterovirus deconjucti" and "Protoparvovirus carnivoran". The ICTV/NCBI
  names are "Enterovirus deconjuncti" and "Protoparvovirus carnivoran1". Both entries record a
  `spellingCorrection`.
- Seven list names are no longer NCBI's current names (for example "Candida auris" is now
  *Candidozyma auris* in NCBI). The seed stores NCBI's current name; the app shows the old one as a
  synonym from NCBI's own name report.
