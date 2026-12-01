// Sources drawer: every source behind the profile with kind, licence, fetch date and cache state,
// plus any conflicts between sources. Opens as a modal side panel; Esc or Close returns focus.
import type { Backend } from "../api/backend";
import type { Profile, Provenance } from "../api/schemas";
import { el } from "./dom";
import { formatDate, relativeAge } from "./format";
import { kindBadge, linkButton, provLine } from "./widgets";

/** SourcesDrawer is one reusable <dialog> element. */
export class SourcesDrawer {
  readonly root: HTMLDialogElement;
  private returnFocus: HTMLElement | null = null;

  /** constructor creates the dialog and wires Esc/backdrop handling. */
  constructor(private readonly backend: Backend) {
    this.root = el("dialog", { class: "drawer", "aria-labelledby": "drawer-title" });
    this.root.addEventListener("close", () => {
      this.returnFocus?.focus();
    });
  }

  /** open fills the drawer for a profile and shows it. */
  open(p: Profile, opener: HTMLElement): void {
    this.returnFocus = opener;
    const close = el("button", { type: "button", class: "button" }, "Close");
    close.addEventListener("click", () => {
      this.root.close();
    });
    const rows = groupBySource(p.sources).map((g) => {
      const first = g.records[0];
      if (!first) return el("li");
      const records = g.records.map((s) =>
        el("li", {}, linkButton(this.backend, s.recordId || s.source, s.url)),
      );
      const recordList =
        records.length <= 3
          ? el("ul", { class: "record-list" }, ...records)
          : el(
              "details",
              {},
              el("summary", {}, `${String(records.length)} records`),
              el("ul", { class: "record-list" }, ...records),
            );
      const fetched = g.records.map((s) => s.fetchedAt).sort();
      const newest = fetched[fetched.length - 1] ?? first.fetchedAt;
      const stale = g.records.some((s) => s.stale);
      const cached = g.records.some((s) => s.fromCache);
      const notes = [...new Set(g.records.map((s) => s.note).filter((n): n is string => !!n))];
      return el(
        "li",
        { class: "source" },
        el("div", { class: "source-head" }, el("strong", {}, g.source), " ", kindBadge(first.kind)),
        el(
          "dl",
          { class: "facts" },
          el("dt", {}, "Records"),
          el("dd", {}, recordList),
          el("dt", {}, "Fetched"),
          el(
            "dd",
            {},
            `${formatDate(newest)} (${relativeAge(newest)})${stale ? " — some stale, shown offline" : cached ? " — from cache" : ""}`,
          ),
          el("dt", {}, "Licence"),
          el("dd", {}, first.license),
          ...notes.flatMap((n) => [el("dt", {}, "Note"), el("dd", {}, n)]),
        ),
      );
    });
    const conflicts =
      p.conflicts.length === 0
        ? null
        : el(
            "section",
            { class: "conflicts" },
            el("h3", {}, "Sources disagree"),
            ...p.conflicts.map((c) =>
              el(
                "div",
                {},
                el("p", {}, `Field: ${c.field}`),
                el("ul", {}, ...c.values.map((v) => el("li", {}, v.value, provLine(this.backend, v.prov)))),
              ),
            ),
            el("p", { class: "muted" }, "Both values are shown; the app does not pick a winner."),
          );
    this.root.replaceChildren(
      el(
        "div",
        { class: "drawer-head" },
        el("h2", { id: "drawer-title" }, "Sources for this profile"),
        close,
      ),
      el(
        "p",
        { class: "muted" },
        "Curated = maintained by an expert organization. Crowd-sourced = anyone can edit. Derived = calculated by this app from sourced numbers.",
      ),
      conflicts ?? el("span"),
      el("ul", { class: "source-list" }, ...rows),
    );
    if (typeof this.root.showModal === "function") this.root.showModal();
    else this.root.setAttribute("open", "");
    close.focus();
  }
}

/** groupBySource collapses many records from one source (e.g. dozens of Wikidata items) into one entry. */
export function groupBySource(sources: Provenance[]): { source: string; records: Provenance[] }[] {
  const order: string[] = [];
  const map = new Map<string, Provenance[]>();
  for (const s of sources) {
    const list = map.get(s.source);
    if (list) list.push(s);
    else {
      map.set(s.source, [s]);
      order.push(s.source);
    }
  }
  return order.map((source) => ({ source, records: map.get(source) ?? [] }));
}
