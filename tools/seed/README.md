# Seed list generator (Phase 1 prototype)

`sources.py` holds the hand-transcribed list entries (with exact "listed as" wording, tiers, and the
evidence page for every disease→organism mapping). `verify.py` resolves each organism through NCBI
Datasets v2, fetches every evidence page to confirm the organism's name appears on it, and writes
`seed-pathogens.json` plus a report of renames, typos and dropped mappings.

Run (network required, ~3 minutes, polite rate):

```bash
cd tools/seed && python3 -I verify.py && cp seed-pathogens.json ../../data/
```

Phase 3 replaces this with a Go tool (`tools/buildseed`) that reads the same inputs, so the project
has one toolchain. Until then this prototype is the documented way to regenerate the file.
