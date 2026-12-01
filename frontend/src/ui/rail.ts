// Left rail: Recents and Favorites from the Go library store.
import type { Backend } from "../api/backend";
import type { Library, LibraryItem } from "../api/schemas";
import { navigate } from "../router";
import { el } from "./dom";
import { isItalicName } from "./format";

/** Rail renders and refreshes the two lists. */
export class Rail {
  readonly root: HTMLElement;
  favorites = new Set<number>();
  /** Favorites first, then recents (no duplicates), for quick picks in the compare view. */
  known: LibraryItem[] = [];

  /** constructor creates the empty rail. */
  constructor(private readonly backend: Backend) {
    this.root = el("nav", { class: "left-rail", "aria-label": "Recents and favorites" });
  }

  /** refresh reloads the library from Go and redraws. */
  async refresh(): Promise<void> {
    const r = await this.backend.getLibrary();
    if (!r.ok) {
      this.root.replaceChildren(el("p", { class: "muted" }, "Recents could not be loaded."));
      return;
    }
    this.draw(r.value);
  }

  /** draw renders both lists. */
  private draw(lib: Library): void {
    this.favorites = new Set(lib.favorites.map((f) => f.taxonId));
    this.known = [...lib.favorites, ...lib.recents.filter((r) => !this.favorites.has(r.taxonId))];
    this.root.replaceChildren(
      el("h2", {}, "Favorites"),
      lib.favorites.length
        ? itemList(lib.favorites)
        : el("p", { class: "muted" }, "Star an organism to keep it here."),
      el("h2", {}, "Recents"),
      lib.recents.length
        ? itemList(lib.recents)
        : el("p", { class: "muted" }, "Organisms you open will be listed here."),
    );
  }
}

/** itemList renders clickable organisms. */
function itemList(items: LibraryItem[]): HTMLElement {
  return el(
    "ul",
    { class: "rail-list" },
    ...items.map((it) => {
      const b = el(
        "button",
        { type: "button", class: "rail-item" },
        el(isItalicName(it.rank, it.group) ? "em" : "span", {}, it.name),
      );
      b.addEventListener("click", () => {
        navigate({ name: "taxon", id: it.taxonId, tab: "overview" });
      });
      return el("li", {}, b);
    }),
  );
}
