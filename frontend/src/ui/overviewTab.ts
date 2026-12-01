// Overview tab: what the organism is, its names, lineage, curated-list status and the
// encyclopedia summary. Every value shows its source; gaps say "not available".
import type { Backend } from "../api/backend";
import type { Profile } from "../api/schemas";
import { navigate } from "../router";
import { el } from "./dom";
import { groupExplanation, isItalicName } from "./format";
import { errorPanel, kindBadge, linkButton, notAvailable, provLine, section, valueList } from "./widgets";

/** synonymKind explains NCBI's synonym kinds in plain words. */
function synonymKind(kind: string): string {
  switch (kind) {
    case "homotypic":
      return "same type material — often a former name";
    case "heterotypic":
      return "judged to be the same organism";
    case "informal":
      return "informal name";
    default:
      return kind;
  }
}

/** rankSentence explains the record's rank in one plain sentence. */
function rankSentence(p: Profile): string {
  if (p.rank === "no rank")
    return "NCBI gives this record no rank (common for virus names below an ICTV species).";
  return `NCBI ranks this record as a ${p.rank}.`;
}

/** overviewTab builds the tab; onRetry reloads the profile when a section failed. */
export function overviewTab(backend: Backend, p: Profile, onRetry: () => void): HTMLElement {
  const failed = (s: string): HTMLElement | null => {
    const e = p.errors.find((x) => x.section === s);
    return e ? errorPanel({ kind: e.kind, message: e.message, retryAfterSec: 0 }, onRetry) : null;
  };

  const what = section(
    "What it is",
    el("p", {}, groupExplanation[p.group], " ", rankSentence(p)),
    el(
      "p",
      { class: "muted" },
      "“Pathogen” is a context, not a rank: many organisms cause disease only in some hosts or conditions, and harmless and harmful strains can share a species name.",
    ),
  );

  const synonyms =
    p.names.synonyms.length === 0
      ? notAvailable("synonyms or former names")
      : el(
          "ul",
          { class: "values" },
          ...p.names.synonyms.map((s) =>
            el(
              "li",
              {},
              el("em", {}, s.value.name),
              s.value.authority ? el("span", { class: "muted" }, ` ${s.value.authority}`) : null,
              el("span", { class: "muted" }, ` — ${synonymKind(s.value.kind)}`),
              provLine(backend, s.prov),
            ),
          ),
        );
  const names = section(
    "Names",
    failed("names") ?? el("span"),
    el("h3", {}, "Scientific name"),
    el(
      "p",
      {},
      el(isItalicName(p.rank, p.group) ? "em" : "span", {}, p.scientificName.value),
      p.authority ? el("span", { class: "muted" }, ` ${p.authority}`) : null,
    ),
    provLine(backend, p.scientificName.prov),
    el("h3", {}, "Common names"),
    valueList(backend, p.names.common, "common names"),
    el("h3", {}, "Synonyms and former names"),
    synonyms,
  );

  const crumbs = el(
    "ol",
    { class: "breadcrumb", "aria-label": "Lineage from the root to this organism" },
    ...p.lineage.map((n) => {
      const isSelf = n.taxonId === p.taxonId;
      const label = el(
        "span",
        {},
        el("span", { class: "crumb-rank" }, `${n.rank}: `),
        isSelf ? el("strong", {}, n.name) : n.name,
      );
      if (isSelf) return el("li", { "aria-current": "page" }, label);
      const b = el("button", { type: "button", class: "link crumb" }, label);
      b.addEventListener("click", () => {
        navigate({ name: "taxon", id: n.taxonId, tab: "overview" });
      });
      return el("li", {}, b);
    }),
  );
  const lineage = section("Lineage", crumbs, provLine(backend, p.lineageProv));

  const direct = p.pathogenLists.filter((l) => !l.via);
  const viaAncestor = p.pathogenLists.filter((l) => l.via);
  const listItem = (l: Profile["pathogenLists"][number]): HTMLElement =>
    el(
      "li",
      {},
      el("strong", {}, l.title),
      el("span", { class: "badge" }, `tier: ${l.tier}`),
      el("div", {}, `Listed as: “${l.listedAs}”`),
      l.via
        ? el(
            "div",
            { class: "muted" },
            `Listed at ${l.via.rank} level (${l.via.name}), not for this organism specifically.`,
          )
        : null,
      el("div", { class: "muted citation" }, l.citation, " ", linkButton(backend, "Open the list", l.url)),
    );
  const lists = section(
    "Curated pathogen lists",
    direct.length > 0
      ? el("div", {}, el("p", {}, "Appears on:"), el("ul", { class: "values" }, ...direct.map(listItem)))
      : el("p", {}, "Not on our curated lists; showing taxonomy data only."),
    viaAncestor.length > 0
      ? el(
          "div",
          {},
          el("p", {}, "A broader group containing it appears on:"),
          el("ul", { class: "values" }, ...viaAncestor.map(listItem)),
        )
      : el("span"),
    el(
      "p",
      { class: "muted" },
      "A list names organisms of public-health concern; it says nothing about every strain. Lists checked: WHO bacterial (2024) and fungal (2022) priority lists, WHO epidemic research priorities (2024), CDC AR Threats (2026), CDC notifiable conditions (2026), WHO neglected tropical diseases.",
    ),
  );

  const summary = section(
    "Encyclopedia summary",
    failed("summary") ??
      (p.summary
        ? el(
            "div",
            {},
            el("p", { class: "extract" }, p.summary.value.extract),
            el(
              "p",
              { class: "attribution" },
              "From Wikipedia, ",
              linkButton(backend, `“${p.summary.value.title}”`, p.summary.prov.url),
              ", text licensed ",
              linkButton(backend, "CC BY-SA 4.0", "https://creativecommons.org/licenses/by-sa/4.0/"),
              ", shown unmodified. ",
              kindBadge(p.summary.prov.kind),
            ),
          )
        : notAvailable("encyclopedia summary")),
  );

  const notes = p.notes.map((n) => el("div", { class: `callout note-${n.kind}`, role: "note" }, n.text));
  return el("div", { class: "tab-panel-body" }, ...notes, what, names, lineage, lists, summary);
}
