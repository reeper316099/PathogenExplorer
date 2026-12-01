# Documentation

| Document | What it covers |
|---|---|
| [INSTALL.md](INSTALL.md) | Downloads per OS, opening the unsigned app, where files are kept, what was tested where |
| [MANUAL-CHECKLIST.md](MANUAL-CHECKLIST.md) | What to click through by hand after a release, with the live network |
| [ARCHITECTURE.md](ARCHITECTURE.md) | Layers, request flow, every Go package and frontend module, data model, files on disk |
| [../DATA-SOURCES.md](../DATA-SOURCES.md) | Every source: endpoints, licence, attribution, rate limits, date accessed |
| [../INTERVIEW.md](../INTERVIEW.md) | Ten plain-language talking points about the design |
| [../CHANGELOG.md](../CHANGELOG.md) | Release notes by version |
| [../ALGORITHMS.md](../ALGORITHMS.md) | Identity, merge, coverage, search ranking, tree layout, seed generation, safety filters, caching |
| [SECURITY.md](SECURITY.md) | Network allowlist, CSP, bound-method surface, file writes, injection defenses, content safety |
| [TESTING.md](TESTING.md) | How to run every check, the fixture pipeline, what is and isn't covered |
| [DECISIONS.md](DECISIONS.md) | Log of decisions with reasons and trade-offs |
| [PHASE1-REPORT.md](PHASE1-REPORT.md) | Data-source verification: endpoints, terms, coverage, seed method |
| [PHASE2-REPORT.md](PHASE2-REPORT.md) | Scaffold, security shell, network layer, cache |
| [PHASE3-REPORT.md](PHASE3-REPORT.md) | Source clients, resolve, merge, search, seed list, fixtures |
| [PHASE4-REPORT.md](PHASE4-REPORT.md) | Milestone A UI |
| [PHASE5-REPORT.md](PHASE5-REPORT.md) | Milestone B UI |
| [PHASE6-REPORT.md](PHASE6-REPORT.md) | Milestone C: browse, tree, exports |
| [PHASE7-REPORT.md](PHASE7-REPORT.md) | Full testing pass: PASS/FAIL checklist, spot-check vs independent sources, performance |
| [PHASE8-REPORT.md](PHASE8-REPORT.md) | Packaging, CI and release workflows |
| [PHASE9-REPORT.md](PHASE9-REPORT.md) | Deliverables, release steps, stretch features |
| [verification/](verification/) | Raw LIVE spot-check table and live smoke log |
| [screenshots/](screenshots/) | Light and dark screenshots of every main view (headless, from recorded data) |
| [print-sample-plasmodium-falciparum.pdf](print-sample-plasmodium-falciparum.pdf) | Print layout rendered by Chromium (stands in for the OS "Save as PDF") |

Also at the repository root: `data/NOTICE.md` (seed list sources and citations) and
`tools/buildseed/README.md`.
