// Compare view: pick two organisms, then see every field side by side with a status (icon AND
// words, never color alone), the sources behind each side, and the honesty banner. The table
// itself is computed in Go (internal/compare) so the CSV export and the screen always agree.
import type { Backend, Cancellable } from "../api/backend";
import type { CompareStatus, Comparison, LibraryItem } from "../api/schemas";
import { navigate } from "../router";
import { el } from "./dom";
import { isItalicName } from "./format";
import { errorPanel, groupBadge, rankBadge, skeleton } from "./widgets";

/** Status icons and words. */
export const STATUS_TEXT: Record<CompareStatus, { icon: string; text: string }> = {
  same: { icon: "=", text: "Same" },
  different: { icon: "≠", text: "Different" },
  missingA: { icon: "∅", text: "Missing in A" },
  missingB: { icon: "∅", text: "Missing in B" },
  missingBoth: { icon: "∅", text: "Not available for either" },
  notComparable: { icon: "—", text: "Not comparable" },
};

/** CompareView owns the compare route. */
export class CompareView {
  readonly root: HTMLElement;
  private pending: Cancellable<Comparison> | undefined;

  /** constructor creates the container. */
  constructor(
    private readonly backend: Backend,
    private readonly flash: (m: string) => void,
  ) {
    this.root = el("div", { class: "compare-view" });
  }

  /** show renders pickers and, when both sides are chosen, the table. */
  show(a: number | null, b: number | null, recent: LibraryItem[]): void {
    this.pending?.cancel();
    const head = el(
      "section",
      { class: "card" },
      el("h1", {}, "Compare two organisms"),
      el("div", { class: "pickers" }, this.picker("A", a, b, recent), this.picker("B", b, a, recent)),
    );
    const out = el("div", { class: "compare-out" });
    this.root.replaceChildren(head, out);
    if (a === null || b === null) {
      out.replaceChildren(el("p", { class: "muted" }, "Choose an organism for both A and B."));
      return;
    }
    out.replaceChildren(skeleton(8));
    const call = this.backend.compare(a, b);
    this.pending = call;
    void call.result.then((r) => {
      if (this.pending !== call) return;
      if (!r.ok) {
        if (r.error.kind === "canceled") return;
        out.replaceChildren(
          errorPanel(r.error, () => {
            this.show(a, b, recent);
          }),
        );
        return;
      }
      out.replaceChildren(this.table(r.value));
      // Pickers for organisms not in recents start as "Taxon N"; show the real names now.
      for (const [side, o] of [
        ["A", r.value.a],
        ["B", r.value.b],
      ] as const) {
        const label = this.root.querySelector(`[data-picker-label="${side}"]`);
        label?.replaceWith(el(isItalicName(o.rank, o.group) ? "em" : "span", {}, o.name));
      }
    });
  }

  /** cancel abandons an in-flight comparison. */
  cancel(): void {
    this.pending?.cancel();
  }

  /** picker shows the chosen organism, or a small search plus recent picks for that side. */
  private picker(
    side: "A" | "B",
    current: number | null,
    other: number | null,
    recent: LibraryItem[],
  ): HTMLElement {
    const set = (id: number | null): void => {
      navigate(side === "A" ? { name: "compare", a: id, b: other } : { name: "compare", a: other, b: id });
    };
    if (current !== null) {
      const change = el("button", { type: "button", class: "link" }, "Change");
      change.addEventListener("click", () => {
        set(null);
      });
      const known = recent.find((r) => r.taxonId === current);
      return el(
        "div",
        { class: "picker" },
        el("h2", {}, `Organism ${side}`),
        el(
          "p",
          {},
          known
            ? el(isItalicName(known.rank, known.group) ? "em" : "span", {}, known.name)
            : el("span", { "data-picker-label": side }, `Taxon ${String(current)}`),
          " ",
          change,
        ),
      );
    }
    const input = el("input", {
      type: "search",
      class: "picker-input",
      placeholder: "Search by name or taxon ID",
      "aria-label": `Search organism ${side}`,
    });
    const results = el("ul", { class: "picker-results" });
    let call: ReturnType<Backend["search"]> | undefined;
    let timer = 0;
    input.addEventListener("input", () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        call?.cancel();
        const q = input.value.trim();
        if (q === "") {
          results.replaceChildren();
          return;
        }
        const c = this.backend.search(q, "");
        call = c;
        void c.result.then((r) => {
          if (call !== c || !r.ok) return;
          results.replaceChildren(
            ...r.value.candidates.slice(0, 8).map((cand) => {
              const b = el(
                "button",
                { type: "button", class: "rail-item" },
                el(isItalicName(cand.rank, cand.group) ? "em" : "span", {}, cand.name),
                el("span", { class: "muted" }, ` · ${cand.rank}`),
              );
              b.addEventListener("click", () => {
                set(cand.taxonId);
              });
              return el("li", {}, b);
            }),
          );
        });
      }, 250);
    });
    const quick = recent
      .filter((r) => r.taxonId !== other)
      .slice(0, 6)
      .map((r) => {
        const b = el(
          "button",
          { type: "button", class: "chip" },
          el(isItalicName(r.rank, r.group) ? "em" : "span", {}, r.name),
        );
        b.addEventListener("click", () => {
          set(r.taxonId);
        });
        return b;
      });
    return el(
      "div",
      { class: "picker" },
      el("h2", {}, `Organism ${side}`),
      input,
      results,
      quick.length > 0
        ? el(
            "div",
            {},
            el("p", { class: "muted" }, "Recently viewed:"),
            el("div", { class: "chips" }, ...quick),
          )
        : el("span"),
    );
  }

  /** table renders the comparison with export and swap actions. */
  private table(c: Comparison): HTMLElement {
    const exportBtn = el("button", { type: "button", class: "button" }, "Export CSV…");
    exportBtn.addEventListener("click", () => {
      void this.backend.exportComparisonCSV(c.a.taxonId, c.b.taxonId).then((r) => {
        if (!r.ok) this.flash(`Export failed: ${r.error.message}`);
        else if (r.value !== "") this.flash(`Saved ${r.value}`);
      });
    });
    const swap = el("button", { type: "button", class: "button secondary" }, "Swap A and B");
    swap.addEventListener("click", () => {
      navigate({ name: "compare", a: c.b.taxonId, b: c.a.taxonId });
    });
    const org = (o: Comparison["a"], label: string): HTMLElement =>
      el(
        "div",
        { class: "compare-org" },
        el("span", { class: "muted" }, `${label}: `),
        el(isItalicName(o.rank, o.group) ? "em" : "span", { class: "sci-name" }, o.name),
        " ",
        rankBadge(o.rank),
        " ",
        groupBadge(o.group),
      );
    const cell = (side: Comparison["rows"][number]["a"]): HTMLElement =>
      el(
        "td",
        {},
        side.values.length === 0
          ? el("span", { class: "na" }, "Not available")
          : el("ul", { class: "cell-values" }, ...side.values.slice(0, 8).map((v) => el("li", {}, v))),
        side.values.length > 8
          ? el("p", { class: "muted" }, `+${String(side.values.length - 8)} more`)
          : null,
        side.sources.length > 0 ? el("p", { class: "cell-sources" }, side.sources.join(" · ")) : null,
        side.atOtherRank ? el("span", { class: "badge rank-note" }, "known at a higher rank") : null,
      );
    return el(
      "section",
      { class: "card compare-result" },
      org(c.a, "A"),
      org(c.b, "B"),
      el(
        "div",
        { class: "callout compare-warnings", role: "note" },
        ...c.warnings.map((w) => el("p", {}, w)),
      ),
      el("div", { class: "header-row" }, exportBtn, swap),
      el(
        "table",
        { class: "data-table compare-table" },
        el("caption", {}, "Field-by-field comparison. Status compares the values as listed by the sources."),
        el(
          "thead",
          {},
          el("tr", {}, ...["Field", "A", "B", "Status"].map((h) => el("th", { scope: "col" }, h))),
        ),
        el(
          "tbody",
          {},
          ...c.rows.map((row) => {
            const st = STATUS_TEXT[row.status];
            return el(
              "tr",
              { class: `st-${row.status}` },
              el("th", { scope: "row" }, row.label, el("div", { class: "muted" }, row.tab)),
              cell(row.a),
              cell(row.b),
              el(
                "td",
                { class: "status" },
                el("span", { class: "status-icon", "aria-hidden": "true" }, st.icon),
                ` ${st.text}`,
                row.note ? el("div", { class: "muted" }, row.note) : null,
              ),
            );
          }),
        ),
      ),
    );
  }
}
