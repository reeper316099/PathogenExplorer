// Profile view: header (name, badges, taxon ID chip, favorite star, coverage, Sources button),
// identity notes, the tab bar and the active tab's panel. The profile loads as one call; each
// section that failed shows its own retry inside its tab, while the rest of the page works.
import type { Backend, Cancellable } from "../api/backend";
import type { Profile } from "../api/schemas";
import { navigate, TABS, type Tab } from "../router";
import { coverageMeter } from "./coverageMeter";
import { currentTab } from "./currentTab";
import { el } from "./dom";
import { formatDate, isItalicName, relativeAge } from "./format";
import { biologyTab } from "./biologyTab";
import { diseaseTab } from "./diseaseTab";
import { genomeTab } from "./genomeTab";
import { overviewTab } from "./overviewTab";
import { printProfile } from "./printView";
import { SourcesDrawer } from "./sourcesDrawer";
import { treatmentTab } from "./treatmentTab";
import type { PanelState } from "./state";
import { assertNever } from "./state";
import { errorPanel, groupBadge, linkButton, rankBadge, skeleton } from "./widgets";

/** Tab labels. */
const TAB_LABEL: Record<Tab, string> = {
  overview: "Overview",
  genome: "Genome",
  biology: "Biology",
  disease: "Disease & Spread",
  treatment: "Treatment & Prevention",
  current: "Current data",
};

/** Hooks lets the shell react to profile events (status bar, recents rail). */
export interface ProfileHooks {
  onLoaded: (p: Profile) => void;
  onFavoriteChanged: () => void;
  flash: (msg: string) => void;
}

/** ProfileView owns the workspace while a taxon route is active. */
export class ProfileView {
  readonly root: HTMLElement;
  private state: PanelState<Profile> = { status: "idle" };
  private pending: Cancellable<Profile> | undefined;
  private id = 0;
  private tab: Tab = "overview";
  private favorite = false;
  private readonly drawer: SourcesDrawer;

  /** constructor creates the container and the shared sources drawer. */
  constructor(
    private readonly backend: Backend,
    private readonly hooks: ProfileHooks,
  ) {
    this.drawer = new SourcesDrawer(backend);
    this.root = el("div", { class: "profile-view" });
  }

  /** show loads (or re-renders) the profile for id on the given tab. */
  show(id: number, tab: Tab, favorites: Set<number>): void {
    this.tab = tab;
    this.favorite = favorites.has(id);
    if (id === this.id && this.state.status === "ready") {
      this.render();
      return;
    }
    this.id = id;
    this.load();
  }

  /** load fetches the profile, canceling any earlier load. */
  private load(): void {
    this.pending?.cancel();
    this.state = { status: "loading" };
    this.render();
    const call = this.backend.getProfile(this.id);
    this.pending = call;
    void call.result.then((r) => {
      if (this.pending !== call) return;
      if (!r.ok) {
        if (r.error.kind === "canceled") return;
        this.state = { status: "error", error: r.error };
      } else {
        const p = r.value;
        this.state = {
          status: "ready",
          data: p,
          fetchedAt: p.scientificName.prov.fetchedAt,
          fromCache: p.scientificName.prov.fromCache,
        };
        if (p.taxonId !== this.id) {
          // Merged ID: keep the URL honest by moving to the current ID (the note explains why).
          this.id = p.taxonId;
          navigate({ name: "taxon", id: p.taxonId, tab: this.tab }, true);
        }
        this.hooks.onLoaded(p);
      }
      this.render();
    });
  }

  /** cancel abandons an in-flight load. */
  cancel(): void {
    this.pending?.cancel();
  }

  /** render draws the current state. */
  private render(): void {
    const s = this.state;
    switch (s.status) {
      case "idle":
        this.root.replaceChildren();
        return;
      case "loading":
        this.root.replaceChildren(
          el("div", { class: "card header-skeleton" }, skeleton(3)),
          el("div", { class: "card" }, skeleton(8)),
        );
        return;
      case "empty":
        this.root.replaceChildren(el("div", { class: "card" }, el("p", {}, s.reason)));
        return;
      case "error":
        this.root.replaceChildren(
          el(
            "div",
            { class: "card" },
            el("h1", {}, `Taxon ${String(this.id)}`),
            errorPanel(s.error, () => {
              this.load();
            }),
          ),
        );
        return;
      case "ready":
        this.root.replaceChildren(this.header(s.data, s.fromCache, s.fetchedAt), this.tabs(s.data));
        return;
      default:
        assertNever(s);
    }
  }

  /** header builds the profile header. */
  private header(p: Profile, fromCache: boolean, fetchedAt: string): HTMLElement {
    const nameEl = el(
      isItalicName(p.rank, p.group) ? "em" : "span",
      { class: "sci-name" },
      p.scientificName.value,
    );
    const star = el(
      "button",
      {
        type: "button",
        class: "icon-button star",
        "aria-pressed": String(this.favorite),
        "aria-label": this.favorite ? "Remove from favorites" : "Add to favorites",
      },
      this.favorite ? "★" : "☆",
    );
    star.addEventListener("click", () => {
      void this.backend.toggleFavorite(p.taxonId).then((r) => {
        if (!r.ok) {
          this.hooks.flash(`Favorite not saved: ${r.error.message}`);
          return;
        }
        this.favorite = r.value;
        this.hooks.onFavoriteChanged();
        this.render();
      });
    });
    const copy = el(
      "button",
      { type: "button", class: "chip taxid-chip", title: "Copy taxon ID" },
      el("code", {}, `taxon ${String(p.taxonId)}`),
      " ⧉",
    );
    copy.addEventListener("click", () => {
      void navigator.clipboard.writeText(String(p.taxonId)).then(
        () => {
          this.hooks.flash(`Copied taxon ID ${String(p.taxonId)}`);
        },
        () => {
          this.hooks.flash("Could not copy to the clipboard");
        },
      );
    });
    const sources = el(
      "button",
      { type: "button", class: "button secondary" },
      `Sources (${String(p.sources.length)})`,
    );
    sources.addEventListener("click", () => {
      this.drawer.open(p, sources);
    });
    const compareBtn = el("button", { type: "button", class: "button secondary" }, "Compare with…");
    compareBtn.addEventListener("click", () => {
      navigate({ name: "compare", a: p.taxonId, b: null });
    });
    const exportMenu = this.exportMenu(p);
    const common = p.names.common.map((c) => c.value);
    return el(
      "header",
      { class: "card profile-header" },
      el(
        "div",
        { class: "profile-title" },
        el("h1", {}, nameEl, p.authority ? el("span", { class: "authority" }, ` ${p.authority}`) : null),
        star,
      ),
      common.length > 0 ? el("p", { class: "common-names" }, common.join(" · ")) : null,
      el(
        "div",
        { class: "header-row" },
        rankBadge(p.rank),
        groupBadge(p.group),
        copy,
        linkButton(this.backend, "NCBI Taxonomy", p.scientificName.prov.url),
        coverageMeter(p.coverage),
        sources,
        compareBtn,
        exportMenu,
      ),
      p.builtIn
        ? el(
            "p",
            { class: "muted builtin-note" },
            `Built-in data, gathered ${formatDate(p.builtIn.gatheredAt)}. Opens without the internet; see the Current data tab to check the sources.`,
          )
        : fromCache
          ? el("p", { class: "muted cache-note" }, `Loaded from cache (fetched ${relativeAge(fetchedAt)}).`)
          : null,
      this.drawer.root,
    );
  }

  /** exportMenu offers JSON, print/PDF and citation exports for the profile. */
  private exportMenu(p: Profile): HTMLElement {
    const item = (label: string, fn: () => Promise<void>): HTMLElement => {
      const b = el("button", { type: "button", class: "menu-item", role: "menuitem" }, label);
      b.addEventListener("click", () => {
        b.closest("details")?.removeAttribute("open"); // close the menu once an item is chosen
        void fn();
      });
      return b;
    };
    return el(
      "details",
      { class: "export-menu" },
      el("summary", { class: "button secondary" }, "Export ▾"),
      el(
        "div",
        { class: "menu", role: "menu" },
        item("Save as JSON…", async () => {
          const r = await this.backend.exportProfileJSON(p.taxonId);
          if (!r.ok) this.hooks.flash(`Export failed: ${r.error.message}`);
          else if (r.value !== "") this.hooks.flash(`Saved ${r.value}`);
        }),
        item("Print / Save as PDF…", async () => {
          const err = await printProfile(this.backend, p);
          if (err) this.hooks.flash(`Print failed: ${err}`);
        }),
        item("Copy citation", async () => {
          const r = await this.backend.getCitation(p.taxonId);
          if (!r.ok) {
            this.hooks.flash(`Citation failed: ${r.error.message}`);
            return;
          }
          try {
            await navigator.clipboard.writeText(r.value);
            this.hooks.flash("Citation copied");
          } catch {
            this.hooks.flash(r.value);
          }
        }),
      ),
    );
  }

  /** tabBody renders the active tab. */
  private tabBody(p: Profile, retry: () => void): HTMLElement {
    switch (this.tab) {
      case "overview":
        return overviewTab(this.backend, p, retry);
      case "genome":
        return genomeTab(this.backend, p, retry);
      case "biology":
        return biologyTab(this.backend, p, retry);
      case "disease":
        return diseaseTab(this.backend, p, retry);
      case "treatment":
        return treatmentTab(this.backend, p);
      case "current":
        return currentTab(this.backend, p);
    }
  }

  /** tabs builds the tab bar (arrow keys move between tabs) and the active panel. */
  private tabs(p: Profile): HTMLElement {
    const retry = (): void => {
      this.load();
    };
    const bar = el("div", { class: "tabs", role: "tablist", "aria-label": "Profile sections" });
    const buttons = TABS.map((t) => {
      const b = el(
        "button",
        {
          type: "button",
          role: "tab",
          id: `tab-${t}`,
          "aria-selected": String(t === this.tab),
          "aria-controls": "tab-panel",
          tabindex: t === this.tab ? "0" : "-1",
          class: "tab",
        },
        TAB_LABEL[t],
      );
      b.addEventListener("click", () => {
        navigate({ name: "taxon", id: p.taxonId, tab: t });
      });
      return b;
    });
    bar.append(...buttons);
    bar.addEventListener("keydown", (e) => {
      const i = TABS.indexOf(this.tab);
      let next = -1;
      if (e.key === "ArrowRight") next = (i + 1) % TABS.length;
      if (e.key === "ArrowLeft") next = (i - 1 + TABS.length) % TABS.length;
      if (e.key === "Home") next = 0;
      if (e.key === "End") next = TABS.length - 1;
      const t = TABS[next];
      if (t !== undefined) {
        e.preventDefault();
        navigate({ name: "taxon", id: p.taxonId, tab: t });
        requestAnimationFrame(() => document.getElementById(`tab-${t}`)?.focus());
      }
    });
    const body = this.tabBody(p, retry);
    return el(
      "div",
      {},
      bar,
      el(
        "div",
        { role: "tabpanel", id: "tab-panel", "aria-labelledby": `tab-${this.tab}`, tabindex: "0" },
        body,
      ),
    );
  }
}
