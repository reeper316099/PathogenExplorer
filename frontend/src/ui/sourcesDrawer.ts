// Sources drawer: every source behind the profile with kind, licence, fetch date and cache state,
// plus any conflicts between sources. Opens as a modal side panel; Esc or Close returns focus.
import type { Backend } from "../api/backend";
import type { Profile } from "../api/schemas";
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
    const rows = p.sources.map((s) =>
      el(
        "li",
        { class: "source" },
        el(
          "div",
          { class: "source-head" },
          linkButton(this.backend, s.source, s.url),
          " ",
          kindBadge(s.kind),
        ),
        el(
          "dl",
          { class: "facts" },
          el("dt", {}, "Record"),
          el("dd", {}, el("code", {}, s.recordId || "—")),
          el("dt", {}, "Fetched"),
          el(
            "dd",
            {},
            `${formatDate(s.fetchedAt)} (${relativeAge(s.fetchedAt)})${s.stale ? " — stale, shown offline" : s.fromCache ? " — from cache" : ""}`,
          ),
          el("dt", {}, "Licence"),
          el("dd", {}, s.license),
          s.note ? el("dt", {}, "Note") : null,
          s.note ? el("dd", {}, s.note) : null,
        ),
      ),
    );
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
