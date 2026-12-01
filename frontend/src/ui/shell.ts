// The app shell: gradient top bar with the search box, left rail (favorites, recents), the
// workspace that shows the current route, and the status bar. Routing is hash-based, so the
// browser history gives back/forward.
import type { Backend } from "../api/backend";
import type { MenuCommand } from "../api/schemas";
import { navigate, parseRoute, type Route } from "../router";
import { aboutView } from "./aboutView";
import { BrowseView } from "./browseView";
import { CompareView } from "./compareView";
import { DashboardView } from "./dashboardView";
import { el } from "./dom";
import { ProfileView } from "./profileView";
import { Rail } from "./rail";
import { SearchView } from "./searchView";
import { StatusBar, describeRetry } from "./statusBar";
import { applyTheme, nextTheme, osPrefersDark, resolveTheme, type Resolved } from "./theme";

/** How often the status bar re-reads network and cache state. */
const STATUS_POLL_MS = 5000;

/** Typing pauses this long before a search runs. */
const SEARCH_DEBOUNCE_MS = 250;

/** Commands arriving twice this close together (menu accelerator + keydown) run once. */
const DUPLICATE_WINDOW_MS = 250;

/** Shell holds the long-lived pieces of the UI. */
export class Shell {
  private readonly status = new StatusBar();
  private readonly search: HTMLInputElement;
  private readonly workspace: HTMLElement;
  private readonly rail: Rail;
  private readonly searchView: SearchView;
  private readonly profileView: ProfileView;
  private readonly compareView: CompareView;
  private readonly browseView: BrowseView;
  private readonly dashboardView: DashboardView;
  private resolved: Resolved = "light";
  private lastCommand: { cmd: MenuCommand; at: number } | undefined;
  private debounce: number | undefined;

  /** constructor builds the static layout inside root. */
  constructor(
    root: HTMLElement,
    private readonly backend: Backend,
  ) {
    this.rail = new Rail(backend);
    this.searchView = new SearchView(backend);
    this.profileView = new ProfileView(backend, {
      onLoaded: () => {
        void this.rail.refresh();
      },
      onFavoriteChanged: () => {
        void this.rail.refresh();
      },
      flash: (m) => {
        this.status.flash(m, 4000);
      },
    });
    this.browseView = new BrowseView(backend);
    this.dashboardView = new DashboardView(backend, () => {
      void this.rail.refresh();
    });
    this.compareView = new CompareView(backend, (m) => {
      this.status.flash(m, 6000);
    });
    this.search = el("input", {
      type: "search",
      id: "search",
      class: "search-input",
      placeholder: "Search organisms — name, common name, synonym or taxon ID (Ctrl/⌘ K)",
      "aria-label": "Search organisms",
      autocomplete: "off",
      spellcheck: "false",
    });
    this.search.addEventListener("input", () => {
      window.clearTimeout(this.debounce);
      this.debounce = window.setTimeout(() => {
        const current = parseRoute(location.hash);
        const group = current.name === "search" ? current.group : "";
        navigate({ name: "search", q: this.search.value, group }, current.name === "search");
      }, SEARCH_DEBOUNCE_MS);
    });
    this.search.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        window.clearTimeout(this.debounce);
        const current = parseRoute(location.hash);
        if (current.name === "search" && current.q === this.search.value) {
          if (!this.searchView.openUnique())
            document.querySelector<HTMLButtonElement>("button.result")?.focus();
        } else {
          navigate({
            name: "search",
            q: this.search.value,
            group: current.name === "search" ? current.group : "",
          });
        }
      } else if (e.key === "ArrowDown") {
        document.querySelector<HTMLButtonElement>("button.result")?.focus();
        e.preventDefault();
      }
    });
    const themeButton = el(
      "button",
      { type: "button", class: "icon-button", "aria-label": "Toggle dark mode (Ctrl or ⌘ + D)" },
      "◐",
    );
    themeButton.addEventListener("click", () => void this.run("toggle-theme"));
    const browseButton = el(
      "button",
      { type: "button", class: "icon-button wide", "aria-label": "Browse organisms by group, list or tree" },
      "Browse",
    );
    browseButton.addEventListener("click", () => {
      navigate({ name: "browse", tab: "groups" });
    });
    const compareButton = el(
      "button",
      { type: "button", class: "icon-button wide", "aria-label": "Compare two organisms" },
      "Compare",
    );
    compareButton.addEventListener("click", () => {
      navigate({ name: "compare", a: null, b: null });
    });
    const aboutButton = el(
      "button",
      { type: "button", class: "icon-button", "aria-label": "About, sources and limitations" },
      "ⓘ",
    );
    aboutButton.addEventListener("click", () => {
      navigate({ name: "about" });
    });
    const home = el(
      "button",
      { type: "button", class: "brand", "aria-label": "PathogenExplorer home: my saved organisms" },
      brandMark(),
      "PathogenExplorer",
    );
    home.addEventListener("click", () => {
      navigate({ name: "home", folder: "" });
    });
    const header = el(
      "header",
      { class: "top-bar" },
      home,
      el("div", { class: "search-wrap", role: "search" }, this.search),
      el("nav", { class: "top-nav", "aria-label": "Sections" }, browseButton, compareButton),
      aboutButton,
      themeButton,
    );
    this.workspace = el("main", { class: "workspace", id: "workspace", tabindex: "-1" });
    root.replaceChildren(
      header,
      el("div", { class: "body" }, this.rail.root, this.workspace),
      this.status.root,
    );
  }

  /** start loads settings and the library, subscribes to events and shows the current route. */
  async start(): Promise<void> {
    const s = await this.backend.getSettings();
    this.resolved = resolveTheme(s.ok ? s.value.theme : "system", osPrefersDark());
    applyTheme(document.documentElement, this.resolved);
    if (!s.ok) this.status.flash(`Could not load settings: ${s.error.message}`, 8000);

    this.backend.onMenuCommand((c) => void this.run(c));
    this.backend.onNetRetry((e) => {
      this.status.flash(describeRetry(e), e.waitMs + 1000);
    });
    document.addEventListener("keydown", (e) => {
      if (!(e.metaKey || e.ctrlKey)) return;
      const k = e.key.toLowerCase();
      if (k === "k" || k === "d") {
        e.preventDefault();
        void this.run(k === "k" ? "focus-search" : "toggle-theme");
      }
    });
    window.addEventListener("hashchange", () => {
      this.route(parseRoute(location.hash));
    });
    await this.rail.refresh();
    this.route(parseRoute(location.hash));
    await this.refreshStatus();
    window.setInterval(() => void this.refreshStatus(), STATUS_POLL_MS);
  }

  /** route shows the view for r. */
  private route(r: Route): void {
    switch (r.name) {
      case "home":
        this.profileView.cancel();
        this.searchView.cancel();
        this.search.value = "";
        this.dashboardView.show(r.folder);
        this.workspace.replaceChildren(this.dashboardView.root);
        return;
      case "search":
        this.profileView.cancel();
        this.dashboardView.cancel();
        if (document.activeElement !== this.search) this.search.value = r.q;
        this.searchView.show(r.q, r.group);
        this.workspace.replaceChildren(this.searchView.root);
        return;
      case "taxon":
        this.searchView.cancel();
        this.dashboardView.cancel();
        this.profileView.show(r.id, r.tab, this.rail.favorites);
        this.workspace.replaceChildren(this.profileView.root);
        return;
      case "compare":
        this.searchView.cancel();
        this.dashboardView.cancel();
        this.profileView.cancel();
        this.compareView.show(r.a, r.b, this.rail.known);
        this.workspace.replaceChildren(this.compareView.root);
        return;
      case "browse":
        this.searchView.cancel();
        this.dashboardView.cancel();
        this.profileView.cancel();
        this.browseView.show(r.tab);
        this.workspace.replaceChildren(this.browseView.root);
        return;
      case "about":
        this.workspace.replaceChildren(aboutView(this.backend));
        return;
    }
  }

  /** run executes a command once, even if both the menu accelerator and keydown deliver it. */
  async run(cmd: MenuCommand): Promise<void> {
    const now = performance.now();
    if (this.lastCommand && this.lastCommand.cmd === cmd && now - this.lastCommand.at < DUPLICATE_WINDOW_MS)
      return;
    this.lastCommand = { cmd, at: now };
    switch (cmd) {
      case "toggle-theme":
        await this.toggleTheme();
        return;
      case "focus-search":
        this.search.focus();
        this.search.select();
        return;
      case "about":
      case "data-sources":
        navigate({ name: "about" });
        return;
      case "export": {
        const r = parseRoute(location.hash);
        if (r.name === "taxon") document.querySelector<HTMLElement>(".export-menu summary")?.click();
        else this.status.flash("Open an organism's profile to export it.", 4000);
        return;
      }
      case "cache-cleared":
        this.status.flash("Cache cleared.", 4000);
        await this.refreshStatus();
        return;
      case "cache-clear-failed":
        this.status.flash("Could not clear the cache. See the log for details.", 8000);
        return;
    }
  }

  /** toggleTheme flips light/dark, applies it immediately and saves the choice. */
  private async toggleTheme(): Promise<void> {
    const choice = nextTheme(this.resolved);
    this.resolved = resolveTheme(choice, osPrefersDark());
    applyTheme(document.documentElement, this.resolved);
    const r = await this.backend.setTheme(choice);
    if (!r.ok) this.status.flash(`Theme not saved: ${r.error.message}`, 6000);
  }

  /** refreshStatus re-reads network and cache state for the status bar. */
  private async refreshStatus(): Promise<void> {
    const r = await this.backend.netStatus();
    if (r.ok) this.status.update(r.value);
    else this.status.showError(r.error.message);
  }
}

/** brandMark is the app icon's glyph (a magnifier over a rod-shaped bacterium), drawn in white. */
function brandMark(): SVGSVGElement {
  const ns = "http://www.w3.org/2000/svg";
  const make = (tag: string, attrs: Record<string, string>): SVGElement => {
    const n = document.createElementNS(ns, tag);
    for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, v);
    return n;
  };
  const svg = make("svg", {
    viewBox: "150 150 720 720",
    class: "brand-mark",
    "aria-hidden": "true",
    focusable: "false",
  });
  const g = make("g", { fill: "none", stroke: "currentColor", "stroke-linecap": "round" });
  g.append(
    make("circle", { cx: "452", cy: "452", r: "262", "stroke-width": "72" }),
    make("path", { d: "M650 650 L812 812", "stroke-width": "110" }),
  );
  const cell = make("rect", {
    x: "315",
    y: "380",
    width: "310",
    height: "120",
    rx: "60",
    fill: "currentColor",
    transform: "rotate(-35 470 440)",
  });
  svg.append(g, cell);
  return svg as SVGSVGElement;
}
