# Talking points

Ten things I can explain about PathogenExplorer in an interview, in plain language. Each has the
short version first, then the details if someone asks.

## 1. What the app does, and why data coverage is the hard part

PathogenExplorer is a desktop app. You type in an organism, like *E. coli* or SARS-CoV-2, and it
shows what the organism is, how big its genome is, what it infects, how it spreads and how it's
treated. Every fact shows its source.

The hard part isn't the interface. It's that no single free source has everything:
- NCBI has excellent taxonomy and genomes, but nothing about disease.
- Wikidata links organisms to diseases, but anyone can edit it.
- Treatment text has strict licence and safety limits.

For my 19 test organisms, host information exists for only 6 and body sites for only 3. So instead
of hiding gaps, I built a **coverage meter**: it shows what fraction of the relevant fields were
actually found for each organism.

## 2. Identity comes from taxon IDs, not names

Names in biology are messy:
- *Clostridium difficile* was renamed *Clostridioides difficile*.
- "Yeast" could mean several species.
- NCBI merges records, so taxon 469598 is now just *E. coli* (562).

So the app turns whatever you type into an **NCBI taxon ID** (NCBI's number for an organism group)
first, and every other source is joined on that number, never on a name. Wikidata items must carry
that exact ID. A BacDive record must be the type strain and list the same ID. If a search is
ambiguous, the app asks you instead of guessing, and it explains why each result matched.

## 3. Merging sources without silently picking a winner

When two sources disagree, for example on Gram stain, I keep **both** values and show the conflict.
A lot of apps quietly pick one.

Every single value carries:
- its source, record ID and link;
- the date it was fetched;
- whether it's **curated** (maintained by experts) or **crowd-sourced**.

If a fact is only known for the genus, it's labeled "known at genus level" instead of being passed
off as species data. And I never borrow data from a "related" organism. HIV-1 shows no linked
diseases, because Wikidata attaches them to a different taxon, and I'd rather show a gap than a
guess.

## 4. Keeping treatment content safe

This is a reference tool for students, not a prescribing tool, so I set hard rules:
- no doses, regimens or schedules;
- no drug lists, which is why I chose not to use Wikidata's "drug used for treatment" property: it
  mixes approved drugs with trial candidates.

The Treatment tab shows at most a short attributed sentence from MedlinePlus, and only if it passes
a filter that rejects any digits or dose, duration or frequency words. It always shows links to the
full CDC, WHO and MedlinePlus pages and a standing "not medical advice" banner. An automated audit
checks every test organism for these rules.

## 5. A network layer that's polite and secure

Every request goes through one Go package, and only five hosts are allowed, over HTTPS only. Each
host gets its own rate limit set **below** its published limit; for example NCBI allows 5 requests
a second and I use 3.

The layer also:
- respects `Retry-After` when a server says "slow down";
- backs off with random jitter;
- caps response sizes;
- merges duplicate requests;
- lets the UI cancel requests that are no longer needed.

Responses go into a 200 MB disk cache with checksums, so the app works offline for anything you've
seen before. The User-Agent is generic, so no personal data leaves the machine. On the UI side,
there's a strict content security policy: the web view can't load anything from the internet, and
Go only exposes 21 named methods, a list a test enforces.

## 6. Why Go + Wails instead of Electron or Rust + Tauri

- **Electron** bundles a whole copy of Chrome. My macOS app is 12 MB; an Electron app is usually over
  100 MB.
- **Tauri** uses the system web view like Wails does, but its back end is Rust. Rust is great but has
  a steep learning curve. Go is simple, has great concurrency (useful when one profile needs about
  ten network calls at once) and has a built-in race detector, which I run on every test.
- **Wails v3** had just become stable. It generates typed TypeScript straight from my Go types, even
  generic ones like `Sourced<T>`, so the front end and back end can't drift apart without a compile
  error.

## 7. Validating API responses and handling API drift

Free APIs change without warning. Every response is parsed into strict Go types, and the front end
validates everything again with zod schemas. If a source returns the wrong shape, that section says
"not available" instead of crashing, and the app writes a local diagnostics log entry ("schema
drift").

Tests never hit the live internet. They replay **real** recorded responses (fixtures). There are
also contract tests that feed deliberately broken copies of those responses and check that they're
rejected. A separate live smoke test checks the real APIs on demand; the last run showed 18 of 18
organisms passing and 0 schema-drift entries.

## 8. How I verified the facts the app shows

I didn't trust my own app. I wrote a spot-check tool that compares the app's facts with
**independent** sources the app never uses:
- NCBI E-utilities instead of NCBI Datasets;
- the Wikidata entity API instead of SPARQL;
- the actual genome files, counting G and C bases myself.

The first run on 11 organisms found **3 mismatches**, and each one taught me something:
1. A Wikidata item for *Homo sapiens* had lost its English label, so the app showed a raw ID.
2. NCBI Datasets' genome size leaves out organelle DNA. For *Toxoplasma* that's the apicoplast, 34,996
   bp.
3. My own checker was hitting Wikidata too fast.

After fixing them, all 88 comparisons matched.

## 9. Trade-offs I made on purpose

- **No map or geography.** No free source has verified distribution data. GBIF shows where people
  *sampled*, not where an organism lives, so a map would look authoritative and be wrong.
- **CDC and WHO are links only.** Their terms don't allow republishing their text.
- **No API keys,** so anyone can run it. The cost is lower rate limits, so a first load takes about
  4 seconds. A cached load takes under 0.1 s.
- **Unsigned installers.** Code-signing certificates cost money, so I documented exactly what
  warnings people will see and how to get past them.

## 10. Limitations, and what I'd do next

- The app window has only been tested by hand on macOS. Windows and Linux are verified by CI (tests
  and builds on all three OSes), but not by a person.
- Coverage depends on what the sources have. Wikidata is crowd-sourced and sometimes odd: it lists
  lab cell lines as "hosts" of SARS-CoV-2. I label that, I don't fix it.
- Next, I'd add:
  - a reverse lookup (disease → organisms);
  - antimicrobial-resistance data from a source with a clear licence;
  - a scheduled check that opens a GitHub issue when an API changes shape.
