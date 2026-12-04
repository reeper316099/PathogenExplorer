// Search view: category chips, example chips, grouped results with "Why this order?", the
// disambiguation heading, and friendly empty / error / offline / rate-limited states.
//
// Results never open by themselves while typing. Pressing Enter opens a result only when the
// resolver says exactly one organism matched exactly (kind "unique"); otherwise the user picks.
import type { Backend, Cancellable } from "../api/backend";
import type { Candidate, Group, SearchResult } from "../api/schemas";
import { navigate } from "../router";
import { el } from "./dom";
import { groupLabel, isItalicName } from "./format";
import { errorPanel, groupBadge, rankBadge, skeleton } from "./widgets";

/** Category chips, in display order. */
const CATEGORIES: { value: Group | ""; label: string }[] = [
  { value: "", label: "All" },
  { value: "bacteria", label: "Bacteria" },
  { value: "virus", label: "Viruses" },
  { value: "fungus", label: "Fungi" },
  { value: "protozoan", label: "Protozoa" },
  { value: "helminth", label: "Helminths" },
  { value: "other", label: "Other" },
];

/** Example searches covering a bacterium, a virus, a mold, a parasite and an ambiguous name. */
export const EXAMPLES: { q: string; hint: string }[] = [
  { q: "Escherichia coli", hint: "bacterium" },
  { q: "Influenza A virus", hint: "virus" },
  { q: "Aspergillus fumigatus", hint: "mold" },
  { q: "Plasmodium falciparum", hint: "parasite" },
  { q: "yeast", hint: "ambiguous common name" },
];

/** Order and headings for result groups. */
const GROUP_ORDER: (Group | "")[] = ["bacteria", "virus", "fungus", "protozoan", "helminth", "other", ""];

/** SearchView owns the results area for one search route. */
export class SearchView {
  readonly root: HTMLElement;
  private pending: Cancellable<SearchResult> | undefined;
  private last: SearchResult | undefined;

  /** constructor builds an empty view. */
  constructor(private readonly backend: Backend) {
    this.root = el("div", { class: "search-view" });
  }

  /** show renders the chips and runs the search for (q, group). */
  show(q: string, group: Group | ""): void {
    this.pending?.cancel();
    const chips = el(
      "div",
      { class: "chips", role: "group", "aria-label": "Category filter" },
      ...CATEGORIES.map((c) => {
        const b = el(
          "button",
          { type: "button", class: "chip", "aria-pressed": String(c.value === group) },
          c.label,
        );
        b.addEventListener("click", () => {
          navigate({ name: "search", q, group: c.value }, true);
        });
        return b;
      }),
    );
    const results = el("div", { class: "results", "aria-live": "polite" });
    this.root.replaceChildren(chips, results);
    if (q.trim() === "") {
      results.replaceChildren(examples());
      return;
    }
    results.replaceChildren(skeleton(5));
    const call = this.backend.search(q, group);
    this.pending = call;
    void call.result.then((r) => {
      if (this.pending !== call) return; // a newer search replaced this one
      if (!r.ok) {
        if (r.error.kind === "canceled") return;
        results.replaceChildren(
          errorPanel(r.error, () => {
            this.show(q, group);
          }),
        );
        return;
      }
      this.last = r.value;
      results.replaceChildren(renderResult(r.value));
    });
  }

  /** openUnique opens the profile when the last search had exactly one exact match (Enter key). */
  openUnique(): boolean {
    const r = this.last;
    if (r?.kind !== "unique") return false;
    const exact = r.candidates.find((c) => c.exact);
    if (!exact) return false;
    navigate({ name: "taxon", id: exact.taxonId, tab: "overview" });
    return true;
  }

  /** cancel abandons any in-flight search (Go cancels its requests too). */
  cancel(): void {
    this.pending?.cancel();
    this.pending = undefined;
  }
}

/** examples is the starting state: clickable example searches (also shown on an empty dashboard). */
export function examples(): HTMLElement {
  return el(
    "div",
    { class: "card welcome" },
    el("h1", {}, "Look up an infectious organism"),
    el(
      "p",
      { class: "safety-note" },
      "Educational reference only. Not medical advice. Every fact shows its source; gaps are shown as “not available”.",
    ),
    el("p", {}, "Search by scientific name, common name, synonym or NCBI taxon ID. Try:"),
    el(
      "div",
      { class: "chips" },
      ...EXAMPLES.map((ex) => {
        const b = el(
          "button",
          { type: "button", class: "chip example" },
          ex.q,
          el("span", { class: "muted" }, ` · ${ex.hint}`),
        );
        b.addEventListener("click", () => {
          navigate({ name: "search", q: ex.q, group: "" });
        });
        return b;
      }),
    ),
  );
}

/** renderResult draws the disambiguation heading and grouped candidates. */
export function renderResult(r: SearchResult): HTMLElement {
  if (r.kind === "none" || r.candidates.length === 0) {
    return el(
      "div",
      { class: "card empty" },
      el("p", {}, r.message || `No organism found for “${r.query}”.`),
    );
  }
  const exactCount = r.candidates.filter((c) => c.exact).length;
  const heading =
    r.kind === "unique"
      ? el("p", { class: "disambiguation" }, "One organism matches exactly. Press Enter or choose it below.")
      : el(
          "p",
          { class: "disambiguation", role: "status" },
          exactCount > 1
            ? `Several organisms match “${r.query}” exactly — pick the one you mean.`
            : `“${r.query}” could mean several organisms — pick the one you mean.`,
        );
  const curated = r.candidates.filter((c) => c.origin !== "ncbiSuggest");
  const suggestions = r.candidates.filter((c) => c.origin === "ncbiSuggest");
  const blocks: HTMLElement[] = [];
  // Set when NCBI could not be reached and only built-in organisms are listed.
  if (r.message) blocks.push(el("p", { class: "note", role: "status" }, r.message));
  for (const g of GROUP_ORDER) {
    const items = curated.filter((c) => c.group === g);
    if (items.length > 0) blocks.push(groupBlock(g === "" ? "Group not yet known" : plural(g), items));
  }
  if (suggestions.length > 0) {
    blocks.push(groupBlock("Other organisms in NCBI (suggestions, not ranked for pathogens)", suggestions));
  }
  const listEl = el("div", { class: "result-groups" }, ...blocks);
  listEl.addEventListener("keydown", (e) => {
    moveFocus(listEl, e);
  });
  return el("div", {}, heading, listEl);
}

/** plural is the group heading. */
function plural(g: Group): string {
  const map: Record<Group, string> = {
    bacteria: "Bacteria",
    virus: "Viruses",
    fungus: "Fungi",
    protozoan: "Protozoa",
    helminth: "Helminths",
    other: "Other",
  };
  return map[g];
}

/** groupBlock renders one heading and its result rows. */
function groupBlock(title: string, items: Candidate[]): HTMLElement {
  return el(
    "section",
    { class: "result-group" },
    el("h2", {}, title),
    el("ul", { class: "result-list" }, ...items.map(resultRow)),
  );
}

/** resultRow is one clickable candidate with badges, notes and its ranking explanation. */
function resultRow(c: Candidate): HTMLElement {
  const nameEl = el(isItalicName(c.rank, c.group) ? "em" : "span", { class: "sci-name" }, c.name);
  const open = el(
    "button",
    { type: "button", class: "result", "data-taxon": String(c.taxonId) },
    nameEl,
    el(
      "span",
      { class: "result-meta" },
      rankBadge(c.rank),
      groupBadge(c.group),
      c.lists > 0
        ? el("span", { class: "badge list" }, `On ${String(c.lists)} curated list${c.lists === 1 ? "" : "s"}`)
        : null,
      el("code", { class: "taxid" }, `taxon ${String(c.taxonId)}`),
    ),
  );
  open.addEventListener("click", () => {
    navigate({ name: "taxon", id: c.taxonId, tab: "overview" });
  });
  const why = el("details", { class: "why" }, el("summary", {}, "Why this order?"), el("p", {}, c.why));
  return el(
    "li",
    {},
    open,
    c.note ? el("p", { class: "note" }, c.note) : null,
    why,
    c.group ? el("span", { class: "sr-only" }, groupLabel[c.group]) : null,
  );
}

/** moveFocus lets Up/Down arrows move between result buttons. */
function moveFocus(container: HTMLElement, e: KeyboardEvent): void {
  if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
  const buttons = Array.from(container.querySelectorAll<HTMLButtonElement>("button.result"));
  const i = buttons.findIndex((b) => b === document.activeElement);
  const next = e.key === "ArrowDown" ? Math.min(buttons.length - 1, i + 1) : Math.max(0, i - 1);
  buttons[next]?.focus();
  e.preventDefault();
}
