# tools/buildseed

Regenerates `data/seed-pathogens.json` from `sources.json` (hand-transcribed rows from the official
lists cited in `data/NOTICE.md`). Needs the live network; takes a few minutes at polite rates.

```bash
go run ./tools/buildseed
```

The method is described in `ALGORITHMS.md` §5. To change the list, edit `sources.json` (keep the
exact "listed as" wording, and add an evidence page for any row where the list names a disease),
then re-run and review the printed report of renames and dropped mappings.
