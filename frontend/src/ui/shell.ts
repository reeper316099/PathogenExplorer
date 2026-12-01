// The app shell: gradient top bar with search, left rail (recents/favorites), main workspace and
// status bar. Phase 2 ships the frame only; search, profiles and browsing arrive in Milestones A–C.
import type { Backend } from "../api/backend";
import type { AppInfo, MenuCommand } from "../api/schemas";
import { el } from "./dom";
import { StatusBar, describeRetry } from "./statusBar";
import { applyTheme, nextTheme, osPrefersDark, resolveTheme, type Resolved } from "./theme";

/** How often the status bar re-reads network and cache state. */
const STATUS_POLL_MS = 5000;

/** Commands arriving twice this close together (menu accelerator + keydown) run once. */
const DUPLICATE_WINDOW_MS = 250;

/** Shell holds references the command handlers need. */
export class Shell {
  private readonly status = new StatusBar();
  private readonly search: HTMLInputElement;
  private readonly dialog: HTMLDialogElement;
  private resolved: Resolved = "light";
  private lastCommand: { cmd: MenuCommand; at: number } | undefined;

  /** constructor builds the static layout inside root. */
  constructor(
    root: HTMLElement,
    private readonly backend: Backend,
  ) {
    this.search = el("input", {
      type: "search",
      id: "search",
      class: "search-input",
      placeholder: "Search arrives in Milestone A",
      "aria-label": "Search organisms (not available in this build yet)",
      disabled: true,
    });
    const themeButton = el(
      "button",
      { type: "button", class: "icon-button", "aria-label": "Toggle dark mode (Ctrl or Cmd + D)" },
      "◐",
    );
    themeButton.addEventListener("click", () => void this.run("toggle-theme"));

    const header = el(
      "header",
      { class: "top-bar" },
      el(
        "div",
        { class: "brand" },
        el("span", { class: "brand-mark", "aria-hidden": "true" }),
        "PathogenExplorer",
      ),
      el("div", { class: "search-wrap" }, this.search),
      themeButton,
    );
    const rail = el(
      "nav",
      { class: "left-rail", "aria-label": "Recents and favorites" },
      el("h2", {}, "Recents"),
      el("p", { class: "muted" }, "Organisms you open will be listed here."),
      el("h2", {}, "Favorites"),
      el("p", { class: "muted" }, "Star an organism to keep it here."),
    );
    const sourcesButton = el("button", { type: "button", class: "button" }, "Data sources and licences");
    sourcesButton.addEventListener("click", () => void this.run("data-sources"));
    const main = el(
      "main",
      { class: "workspace", id: "workspace" },
      el(
        "section",
        { class: "card welcome" },
        el("h1", {}, "An educational reference for infectious organisms"),
        el(
          "p",
          { class: "safety-note" },
          "Educational reference only. Not medical advice. Every fact will show its source, and gaps are shown as “not available”.",
        ),
        el(
          "p",
          {},
          "This build contains the app frame, network layer and cache. Organism search and profiles arrive in Milestone A.",
        ),
        sourcesButton,
      ),
    );
    this.dialog = el("dialog", { class: "dialog", "aria-labelledby": "dialog-title" });
    root.replaceChildren(header, el("div", { class: "body" }, rail, main), this.status.root, this.dialog);
  }

  /** start loads settings, subscribes to events and begins status polling. */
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
      const mod = e.metaKey || e.ctrlKey;
      if (!mod) return;
      if (e.key.toLowerCase() === "k") {
        e.preventDefault();
        void this.run("focus-search");
      } else if (e.key.toLowerCase() === "d") {
        e.preventDefault();
        void this.run("toggle-theme");
      }
    });
    await this.refreshStatus();
    window.setInterval(() => void this.refreshStatus(), STATUS_POLL_MS);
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
        return;
      case "about":
        await this.showAbout();
        return;
      case "data-sources":
        await this.showDataSources();
        return;
      case "export":
        this.status.flash("Export arrives in Milestone C.", 4000);
        return;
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

  /** showAbout opens the About dialog with build info and the educational-use statement. */
  private async showAbout(): Promise<void> {
    const info = await this.backend.appInfo();
    const body = info.ok
      ? el(
          "dl",
          { class: "facts" },
          ...pair("Version", info.value.version),
          ...pair("Platform", info.value.platform),
          ...pair("Built with", info.value.goVersion),
        )
      : el("p", { class: "error" }, `Could not read app info: ${info.error.message}`);
    this.openDialog(
      "About PathogenExplorer",
      el("p", {}, "An educational desktop reference for infectious organisms. Not medical advice."),
      body,
      el(
        "p",
        { class: "muted" },
        "Code: MIT licence. Data and text belong to their providers under their own licences.",
      ),
    );
  }

  /** showDataSources lists the hosts the app contacts (from Go, so it can't drift from the code). */
  private async showDataSources(): Promise<void> {
    const info = await this.backend.appInfo();
    const list = info.ok ? hostList(info.value) : el("p", { class: "error" }, info.error.message);
    this.openDialog(
      "Data sources and licences",
      el("p", {}, "The app only contacts these hosts, over HTTPS, at polite rates:"),
      list,
      el(
        "p",
        { class: "muted" },
        "Full licence and attribution details are added with the profile pages in Milestone A.",
      ),
    );
  }

  /** openDialog fills the shared <dialog> with a title, content and a Close button. */
  private openDialog(title: string, ...content: Node[]): void {
    const close = el("button", { type: "button", class: "button" }, "Close");
    close.addEventListener("click", () => {
      this.dialog.close();
    });
    this.dialog.replaceChildren(
      el("h2", { id: "dialog-title" }, title),
      ...content,
      el("div", { class: "dialog-actions" }, close),
    );
    if (typeof this.dialog.showModal === "function") this.dialog.showModal();
    else this.dialog.setAttribute("open", "");
    close.focus();
  }
}

/** pair builds one term/definition row. */
function pair(term: string, value: string): HTMLElement[] {
  return [el("dt", {}, term), el("dd", {}, value)];
}

/** hostList renders API hosts in monospace. */
function hostList(info: AppInfo): HTMLElement {
  return el("ul", { class: "host-list" }, ...info.apiHosts.map((h) => el("li", {}, el("code", {}, h))));
}
