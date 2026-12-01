// Browse view: by group, by curated list (with version and citation), and the lineage tree.
// Counts always state their basis: they count organisms in the curated list, not all species.
import type { Backend } from "../api/backend";
import type { Browse, BrowseItem } from "../api/schemas";
import { navigate, type BrowseTab } from "../router";
import { el } from "./dom";
import { groupLabel, isItalicName } from "./format";
import { LineageTree } from "./lineageTree";
import { errorPanel, groupBadge, linkButton, rankBadge, skeleton } from "./widgets";

/** Tab labels. */
const TAB_LABEL: Record<BrowseTab, string> = {
  groups: "By group",
  lists: "By curated list",
  tree: "Lineage tree",
};

/** BrowseView owns the browse route; data loads once and is reused. */
export class BrowseView {
  readonly root: HTMLElement;
  private data: Browse | undefined;
  private tree: LineageTree | undefined;

  /** constructor creates the container. */
  constructor(private readonly backend: Backend) {
    this.root = el("div", { class: "browse-view" });
  }

  /** show renders the chosen tab, loading data on first use. */
  show(tab: BrowseTab): void {
    const bar = el(
      "div",
      { class: "tabs", role: "tablist", "aria-label": "Browse by" },
      ...(Object.keys(TAB_LABEL) as BrowseTab[]).map((t) => {
        const b = el(
          "button",
          {
            type: "button",
            role: "tab",
            class: "tab",
            "aria-selected": String(t === tab),
            tabindex: t === tab ? "0" : "-1",
          },
          TAB_LABEL[t],
        );
        b.addEventListener("click", () => {
          navigate({ name: "browse", tab: t });
        });
        return b;
      }),
    );
    const body = el("div", { class: "browse-body" });
    this.root.replaceChildren(el("h1", {}, "Browse"), bar, body);
    if (tab === "tree") {
      this.showTree(body);
      return;
    }
    if (this.data) {
      body.replaceChildren(tab === "groups" ? this.groups(this.data) : this.lists(this.data));
      return;
    }
    body.replaceChildren(skeleton(6));
    void this.backend.browse().then((r) => {
      if (!r.ok) {
        body.replaceChildren(
          errorPanel(r.error, () => {
            this.show(tab);
          }),
        );
        return;
      }
      this.data = r.value;
      body.replaceChildren(tab === "groups" ? this.groups(r.value) : this.lists(r.value));
    });
  }

  /** showTree loads the tree once and keeps its state (expanded nodes, zoom) between visits. */
  private showTree(body: HTMLElement): void {
    if (this.tree) {
      body.replaceChildren(this.tree.root);
      return;
    }
    body.replaceChildren(skeleton(6));
    void this.backend.getTree().then((r) => {
      if (!r.ok) {
        body.replaceChildren(
          errorPanel(r.error, () => {
            this.showTree(body);
          }),
        );
        return;
      }
      this.tree = new LineageTree(r.value);
      body.replaceChildren(this.tree.root);
    });
  }

  /** groups renders one card per group with its organisms. */
  private groups(b: Browse): HTMLElement {
    return el(
      "div",
      {},
      el("p", { class: "muted basis" }, b.basis),
      ...b.groups
        .filter((g) => g.count > 0)
        .map((g) =>
          el(
            "section",
            { class: "card panel" },
            el("h2", {}, groupBadge(g.group), ` ${groupLabel[g.group]} — ${String(g.count)}`),
            organismList(g.items),
          ),
        ),
    );
  }

  /** lists renders one section per curated list with citation and members. */
  private lists(b: Browse): HTMLElement {
    return el(
      "div",
      {},
      el("p", { class: "muted basis" }, b.basis),
      ...b.lists.map((l) =>
        el(
          "section",
          { class: "card panel" },
          el("h2", {}, `${l.title} (${String(l.count)})`),
          el(
            "p",
            { class: "citation" },
            `${l.publisher}, ${String(l.year)}. ${l.citation} `,
            linkButton(this.backend, "Open the list", l.url),
          ),
          el(
            "table",
            { class: "data-table" },
            el(
              "thead",
              {},
              el(
                "tr",
                {},
                ...["Organism", "Tier", "Listed as", "Basis"].map((h) => el("th", { scope: "col" }, h)),
              ),
            ),
            el(
              "tbody",
              {},
              ...l.members.map((m) =>
                el(
                  "tr",
                  {},
                  el("td", {}, openButton(m)),
                  el("td", {}, m.tier),
                  el("td", {}, m.listedAs),
                  el(
                    "td",
                    {},
                    m.viaMapping
                      ? el(
                          "span",
                          {},
                          "list names a disease; mapping verified on ",
                          linkButton(this.backend, "official page", m.viaMapping),
                        )
                      : "named on the list",
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/** openButton opens an organism's profile. */
function openButton(it: BrowseItem): HTMLElement {
  const b = el(
    "button",
    { type: "button", class: "link" },
    el(isItalicName(it.rank, it.group) ? "em" : "span", {}, it.name),
  );
  b.addEventListener("click", () => {
    navigate({ name: "taxon", id: it.taxonId, tab: "overview" });
  });
  return b;
}

/** organismList renders a compact list of organisms with rank badges. */
function organismList(items: BrowseItem[]): HTMLElement {
  return el(
    "ul",
    { class: "browse-list" },
    ...items.map((it) =>
      el(
        "li",
        {},
        openButton(it),
        " ",
        rankBadge(it.rank),
        it.lists > 1 ? el("span", { class: "badge list" }, `${String(it.lists)} lists`) : null,
      ),
    ),
  );
}
