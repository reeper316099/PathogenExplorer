// Genome tab: genome size and GC content from the assemblies chosen by the documented rule,
// assembly counts by level, and a plain explanation of what the numbers mean.
// A comparison bar against reference genomes is intentionally not shown: it would need a
// verified set of reference values, which Milestone A does not have.
import type { Backend } from "../api/backend";
import type { Profile } from "../api/schemas";
import { el } from "./dom";
import { formatBp, formatCount, levelLabel } from "./format";
import { errorPanel, kindBadge, linkButton, notAvailable, provLine, section } from "./widgets";

/** gcCell shows derived GC% with NCBI's rounded value beside it, or "not available". */
function gcCell(derived: number | null, reported: number | null): HTMLElement {
  if (derived === null && reported === null) return el("td", { class: "na" }, "Not available");
  return el(
    "td",
    {},
    derived !== null ? `${derived.toFixed(2)}%` : "—",
    reported !== null ? el("span", { class: "muted" }, ` (NCBI: ${String(reported)}%)`) : null,
  );
}

/** genomeTab builds the tab; onRetry reloads when the genome section failed. */
export function genomeTab(backend: Backend, p: Profile, onRetry: () => void): HTMLElement {
  const g = p.genome;
  const err = p.errors.find((e) => e.section === "genome");
  const explain = el(
    "div",
    { class: "callout" },
    el(
      "p",
      {},
      "Genome size is the total length of the assembled DNA (or RNA) sequence, in base pairs (bp). GC content is the share of G and C bases; it differs a lot between organisms.",
    ),
    el(
      "p",
      {},
      `Which assemblies are shown: ${g.basis}. When several match, all are listed side by side — none is picked as “the” genome. Strains of one species can differ in size.`,
    ),
  );

  let assemblies: HTMLElement;
  if (err) {
    assemblies = errorPanel({ kind: err.kind, message: err.message, retryAfterSec: 0 }, onRetry);
  } else if (g.assemblies.length === 0) {
    assemblies = el(
      "div",
      {},
      notAvailable("genome assembly matching the rule"),
      linkButton(
        backend,
        "Browse all NCBI genomes for this taxon",
        `https://www.ncbi.nlm.nih.gov/datasets/genome/?taxon=${String(p.taxonId)}`,
      ),
    );
  } else {
    assemblies = el(
      "div",
      {},
      el(
        "table",
        { class: "data-table" },
        el(
          "caption",
          {},
          g.total > g.shown
            ? `Showing ${String(g.shown)} of ${String(g.total)} matching assemblies`
            : `${String(g.shown)} matching assembl${g.shown === 1 ? "y" : "ies"}`,
        ),
        el(
          "thead",
          {},
          el(
            "tr",
            {},
            ...["Organism / strain", "Assembly", "Level", "Size"].map((h) => el("th", { scope: "col" }, h)),
            el("th", { scope: "col" }, "GC content ", kindBadge("derived")),
            el("th", { scope: "col" }, "Sequences"),
          ),
        ),
        el(
          "tbody",
          {},
          ...g.assemblies.map((a) =>
            el(
              "tr",
              {},
              el("td", {}, a.value.organismName),
              el("td", {}, linkButton(backend, a.value.accession, a.prov.url)),
              el("td", {}, a.value.level),
              el(
                "td",
                { class: "num" },
                formatBp(a.value.sizeBp),
                a.value.organelles > 0
                  ? el(
                      "div",
                      { class: "muted size-note" },
                      `excludes ${String(a.value.organelles)} organelle sequence${a.value.organelles === 1 ? "" : "s"} (e.g. mitochondrion, apicoplast)`,
                    )
                  : null,
              ),
              gcCell(a.value.gcPercent, a.value.gcReported),
              el("td", { class: "num" }, a.value.sequences > 0 ? String(a.value.sequences) : "—"),
            ),
          ),
        ),
      ),
      g.assemblies[0] ? provLine(backend, g.assemblies[0].prov) : el("span"),
      el(
        "p",
        { class: "muted" },
        "GC content is calculated by this app from NCBI's base counts (labeled derived); NCBI's own figure, rounded to 0.5, is shown in brackets.",
      ),
    );
  }

  const molType = g.molType
    ? el(
        "div",
        {},
        el("p", {}, "Genome type: ", el("strong", {}, g.molType.value)),
        provLine(backend, g.molType.prov),
      )
    : el("span");

  const counts =
    g.levelCounts.length === 0 && !g.allCount
      ? notAvailable("assembly counts")
      : el(
          "div",
          {},
          g.allCount
            ? el(
                "p",
                {},
                "All assemblies NCBI lists for this taxon: ",
                el("strong", {}, formatCount(g.allCount.value)),
              )
            : el("span"),
          g.levelCounts.length > 0
            ? el(
                "table",
                { class: "data-table narrow" },
                el("caption", {}, "Assemblies by completeness level"),
                el(
                  "thead",
                  {},
                  el("tr", {}, el("th", { scope: "col" }, "Level"), el("th", { scope: "col" }, "Assemblies")),
                ),
                el(
                  "tbody",
                  {},
                  ...g.levelCounts.map((c) =>
                    el(
                      "tr",
                      {},
                      el("td", {}, levelLabel(c.value.level)),
                      el("td", { class: "num" }, formatCount(c.value.count)),
                    ),
                  ),
                ),
              )
            : el("span"),
          g.levelCounts[0] ? provLine(backend, g.levelCounts[0].prov) : el("span"),
          el(
            "p",
            { class: "muted" },
            "Counts are shown exactly as NCBI reports them; the per-level numbers come from separate queries and need not add up to the overall total.",
          ),
        );

  return el(
    "div",
    { class: "tab-panel-body" },
    explain,
    section("Genome size and GC content", molType, assemblies),
    section("Assembly counts", counts),
  );
}
