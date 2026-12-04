# Manual click-through after a release

Do this on your own machine with the **live network on**, using the installer from the GitHub
Release, not a local build. Tick each box. Anything that fails goes in a GitHub issue, with a
screenshot and the app version from the About page.

## 1. Install and first launch (about 5 min)

- [ ] Download your OS's file and `SHA256SUMS`, then check the hash (see [INSTALL.md](INSTALL.md))
- [ ] The unsigned-app warning matches what INSTALL.md describes, and the steps there get you in
- [ ] The app opens to the search screen. The About page shows the release version (e.g. 0.1.1, not "-dev")
- [ ] The light/dark toggle works and the choice is still there after a restart

## 2. The whole test set (about 25 min)

For each organism: search it, open the profile, and check:
- Overview, Biology, Genome, Disease & spread and Treatment & prevention all load. "Not available"
  is fine; a spinner that never stops is not.
- The coverage meter shows.
- The Sources drawer lists at least NCBI.
- The Treatment tab shows the safety banner.

| Search for | Expect |
|---|---|
| `E. coli` | *Escherichia coli*; BacDive morphology; genome ≈ 4.64 Mb, GC ≈ 50.8% |
| `staphylococus aureus` (typo on purpose) | *Staphylococcus aureus* at the top; the "Why" text mentions a close spelling |
| `Mycobacterium tuberculosis` | Tuberculosis; transmission "airborne"; genome ≈ 4.41 Mb, GC ≈ 65.6% |
| `Clostridium difficile` (old name) | Resolves to *Clostridioides difficile*, with a note that the search term is a synonym |
| `SARS-CoV-2` | Rank "no rank"; hosts include cell lines, badged crowd-sourced; genome 29,903 bp |
| `Influenza A` | Virus profile loads; Biology shows virus-specific fields |
| `HIV-1` | Host shows *Homo sapiens* (not a Q-number) |
| `HSV-1` | Herpes simplex in disease links |
| `Norovirus` | Loads; missing fields say "not available" |
| `Candida albicans` | Fungus profile; genome ≈ 14.3 Mb |
| `Aspergillus fumigatus` | Aspergillosis-related disease links |
| `Candida auris` (old name) | Resolves to *Candidozyma auris* |
| `plasmodium falciparum` | Malaria; vector *Anopheles*; GC ≈ 19.3% |
| `toxoplasma` | Top result is the **genus** *Toxoplasma* (an exact name match), not the species |
| `Toxoplasma gondii` | Species profile; Genome says "excludes 1 organelle sequence" |
| `Ascaris lumbricoides` | Helminth profile loads |
| `Taenia solium` | Host includes pig; genome ≈ 130 Mb |
| `Bacillus subtilis` | Loads; not on a priority pathogen list |
| `Dientamoeba fragilis` | Loads; sparse data shown honestly |
| `469598` | Merged ID, redirects to *E. coli* with a note |
| `3` | Says no record exists, without crashing |
| `yeast` and `strep` | A disambiguation list, not a guess |

## 3. Features (about 10 min)

- [ ] **Compare**: pick E. coli and SARS-CoV-2. The table fills in (fields that don't apply to one
      group say so), and the exported CSV opens in a spreadsheet
- [ ] **Browse**: filter by group, then open an organism from the list
- [ ] **Lineage tree**: expand and collapse with the mouse and with arrow keys / Home / End
- [ ] **Export JSON** of a profile; the save dialog appears and the file opens
- [ ] **Print / Save as PDF** of *P. falciparum*; the OS print dialog appears and the PDF has every
      section plus sources
- [ ] **Favorites** and **recent**: star an organism, restart, and it's still there
- [ ] A **link-out** (CDC, WHO, MedlinePlus) opens in your normal browser
- [ ] **Offline**: turn Wi-Fi off, then reopen a profile you've viewed before. It loads from the
      cache and the status bar says offline. A new organism shows a clear offline message
- [ ] **Clear cache** in Settings, then reopen a profile. It loads again from the network

## 3b. My organisms dashboard (about 10 min)

- [ ] Click the **PathogenExplorer logo**: the dashboard lists every organism you opened in step 2,
      most recent first, each with a size, coverage and "Saved" date
- [ ] The cache total in the dashboard header roughly matches the status bar
- [ ] **New folder** → "Respiratory"; open it; inside it make "Viral"; the path at the top reads
      "All organisms › Respiratory › Viral" and each step takes you back
- [ ] Drag SARS-CoV-2 onto "Respiratory"; use **Folders…** to also put it in a second folder; it
      shows in both
- [ ] **Move to…** on "Respiratory" greys out itself and "Viral"
- [ ] **Refresh** an organism: the message says how many responses were downloaded. Turn Wi-Fi off
      and Refresh again: it says the saved data was kept, and the card is unchanged
- [ ] **Delete…** on a folder lists the organisms "everything inside" would remove; "Delete folder
      only" keeps them all
- [ ] Delete one organism (two clicks); the dashboard total goes down; reopening it downloads again
- [ ] Quit and reopen the app: folders and saved organisms are still there
- [ ] Upgrading from 0.1.x: your old recents and favorites appear on the dashboard

## 3c. Built-in data and Current data (about 10 min)

- [ ] Turn Wi-Fi **off**, then open *E. coli*, *P. falciparum* and SARS-CoV-2: every tab loads, with
      "Built-in data, gathered …" at the top
- [ ] About shows how many organisms are built in and when they were gathered
- [ ] **Current data** tab: nothing is checked until you press a button. Offline, a check says it
      could not check
- [ ] Turn Wi-Fi on; **Check all sources**: each card says same or differs, and the other tabs are
      unchanged
- [ ] Search an organism that is **not** on the curated list: it still loads from the internet

## 4. Per-OS rendering

- [ ] Fonts, colors, scrollbars and the header gradient look reasonable. Small differences from the
      screenshots are expected (different web engine)
- [ ] Resize the window to its smallest size; nothing overlaps
- [ ] Windows only: the Start menu entry works, and "Add or remove programs" uninstalls it
- [ ] Linux only: the app appears in the app launcher (Education category)
