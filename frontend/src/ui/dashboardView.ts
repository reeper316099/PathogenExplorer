// The home dashboard ("My organisms"). Every organism the user opens is saved automatically;
// this page lists them as cards with how much space each uses, lets the user organize them into
// nested folders (like a file manager), refresh or delete them. Folders are labels: an organism
// can be in several, and one in no folder sits at the top level.
//
// Everything that changes data goes through Go (EditLibrary / RefreshOrganism), which checks every
// rule again; this view only decides what to show and asks before anything is deleted. Every
// action is available from buttons and menus; drag and drop is a shortcut, never the only way.
import type { Backend, Cancellable } from "../api/backend";
import type { Dashboard, DashboardItem, Folder, LibraryOp, RefreshResult } from "../api/schemas";
import { navigate } from "../router";
import {
  childFolders,
  coverageText,
  folderStats,
  itemsIn,
  moveTargets,
  pathTo,
  sortItems,
  wouldDelete,
  type SortKey,
} from "./dashboardModel";
import { el, formatBytes } from "./dom";
import { formatDate, isItalicName, relativeAge } from "./format";
import { examples } from "./searchView";
import { describeError, groupBadge, rankBadge, skeleton } from "./widgets";

/** What is being dragged: an organism (with the folder it is shown in) or a folder. */
type Drag = { kind: "item"; taxonId: number; from: string } | { kind: "folder"; folderId: string };

/** The MIME type used for drags inside the dashboard (nothing else accepts it). */
const DRAG_TYPE = "application/x-pathogenexplorer";

const SORTS: { key: SortKey; label: string }[] = [
  { key: "recent", label: "Last opened" },
  { key: "name", label: "Name" },
  { key: "size", label: "Size" },
  { key: "group", label: "Group" },
];

/** DashboardView renders the home page for one folder. */
export class DashboardView {
  readonly root = el("div", { class: "dashboard" });
  private data: Dashboard | undefined;
  private folder = "";
  private sort: SortKey = "recent";
  private readonly status = el("p", { class: "dash-status", role: "status", "aria-live": "polite" });
  private refreshing = new Map<number, Cancellable<RefreshResult>>();
  private dragging: Drag | undefined;

  /** constructor takes the backend and a callback for when saved data changes (the rail). */
  constructor(
    private readonly backend: Backend,
    private readonly onChanged: () => void,
  ) {}

  /** show loads the dashboard and draws the given folder ("" = top level). */
  show(folder: string): void {
    this.folder = folder;
    if (!this.data) this.root.replaceChildren(skeleton(5));
    void this.load();
  }

  /** cancel stops any refresh in progress (the user left the page). */
  cancel(): void {
    for (const c of this.refreshing.values()) c.cancel();
    this.refreshing.clear();
  }

  /** load fetches the dashboard from Go and draws it. */
  private async load(): Promise<void> {
    const r = await this.backend.getDashboard();
    if (!r.ok) {
      this.root.replaceChildren(
        el(
          "div",
          { class: "card empty" },
          el("p", {}, `Saved organisms could not be loaded: ${describeError(r.error)}`),
        ),
      );
      return;
    }
    this.data = r.value;
    if (this.folder !== "" && !r.value.folders.some((f) => f.id === this.folder)) {
      navigate({ name: "home", folder: "" }, true); // the folder was deleted
      return;
    }
    this.draw();
  }

  /** edit sends one change to Go, then redraws from the dashboard Go returns. */
  private async edit(op: LibraryOp, done: string): Promise<boolean> {
    const r = await this.backend.editLibrary(op);
    if (!r.ok) {
      this.say(describeError(r.error));
      return false;
    }
    this.data = r.value;
    this.draw();
    this.say(done);
    this.onChanged();
    return true;
  }

  /** say announces a result in the page's live region. */
  private say(msg: string): void {
    this.status.textContent = msg;
  }

  /** draw renders the whole page from this.data. */
  private draw(): void {
    const d = this.data;
    if (!d) return;
    if (d.items.length === 0 && d.folders.length === 0) {
      this.root.replaceChildren(
        el(
          "div",
          { class: "card dash-intro" },
          el("h1", {}, "My organisms"),
          el(
            "p",
            {},
            "Every organism you open is saved here automatically, so it opens instantly next time — even offline. You can sort them into folders, see how much space each one uses, refresh or delete them.",
          ),
        ),
        examples(),
      );
      return;
    }
    const folders = childFolders(d, this.folder);
    const items = sortItems(itemsIn(d, this.folder), this.sort);
    const parts: (HTMLElement | null)[] = [
      this.header(d),
      this.breadcrumb(d),
      this.status,
      folders.length
        ? el(
            "section",
            { class: "dash-section", "aria-label": "Folders" },
            el("h2", {}, "Folders"),
            el("ul", { class: "dash-grid" }, ...folders.map((f) => el("li", {}, this.folderCard(d, f)))),
          )
        : null,
      el(
        "section",
        { class: "dash-section", "aria-label": "Organisms" },
        el("h2", {}, this.folder === "" ? "Organisms not in a folder" : "Organisms in this folder"),
        items.length
          ? el("ul", { class: "dash-grid" }, ...items.map((it) => el("li", {}, this.itemCard(d, it))))
          : el(
              "p",
              { class: "muted" },
              this.folder === ""
                ? "Every saved organism is in a folder."
                : "No organisms here yet. Use “Folders…” on an organism, or drag one onto this folder.",
            ),
      ),
    ];
    this.root.replaceChildren(...parts.filter((p): p is HTMLElement => p !== null));
  }

  /** header shows the title, totals and the toolbar. */
  private header(d: Dashboard): HTMLElement {
    const newFolder = el("button", { type: "button", class: "button" }, "New folder");
    const form = this.nameForm("New folder name", "", "Create", async (name) =>
      this.edit({ kind: "createFolder", parentId: this.folder, name }, `Folder “${name}” created.`),
    );
    form.hidden = true;
    newFolder.addEventListener("click", () => {
      form.hidden = false;
      form.querySelector("input")?.focus();
    });
    const sort = el(
      "select",
      { id: "dash-sort", "aria-label": "Sort organisms by" },
      ...SORTS.map((s) => el("option", { value: s.key, selected: s.key === this.sort }, s.label)),
    );
    sort.addEventListener("change", () => {
      this.sort = sort.value as SortKey;
      this.draw();
    });
    const outOfDate = d.items.filter((i) => i.outOfDate).length;
    return el(
      "div",
      { class: "dash-header" },
      el("h1", {}, "My organisms"),
      el(
        "p",
        { class: "muted dash-totals" },
        `${String(d.items.length)} saved · ${String(d.folders.length)} ${d.folders.length === 1 ? "folder" : "folders"} · ${formatBytes(d.cacheBytes)} of ${formatBytes(d.cacheMax)} cache used`,
        outOfDate ? ` · ${String(outOfDate)} out of date` : "",
      ),
      el(
        "div",
        { class: "dash-toolbar" },
        newFolder,
        el("label", { for: "dash-sort", class: "muted" }, "Sort by"),
        sort,
      ),
      form,
    );
  }

  /** breadcrumb is the path to the current folder; each step is a button and a drop target. */
  private breadcrumb(d: Dashboard): HTMLElement {
    const steps: { id: string; label: string }[] = [
      { id: "", label: "All organisms" },
      ...pathTo(d, this.folder).map((f) => ({ id: f.id, label: f.name })),
    ];
    return el(
      "nav",
      { class: "breadcrumb", "aria-label": "Folder path" },
      el(
        "ol",
        {},
        ...steps.map((s, i) => {
          const current = i === steps.length - 1;
          const b = el(
            "button",
            { type: "button", class: "crumb", "aria-current": current ? "location" : undefined },
            s.label,
          );
          b.addEventListener("click", () => {
            if (!current) navigate({ name: "home", folder: s.id });
          });
          this.dropTarget(b, s.id);
          return el("li", {}, b);
        }),
      ),
    );
  }

  /** folderCard shows a folder with its totals and actions. */
  private folderCard(d: Dashboard, f: Folder): HTMLElement {
    const st = folderStats(d, f.id);
    const open = el(
      "button",
      { type: "button", class: "dash-title folder-title" },
      el("span", { class: "folder-icon", "aria-hidden": "true" }),
      f.name,
    );
    open.addEventListener("click", () => {
      navigate({ name: "home", folder: f.id });
    });
    const card = el(
      "article",
      {
        class: "card dash-card folder-card",
        "aria-label": `Folder ${f.name}`,
        draggable: "true",
        "data-folder": f.id,
      },
      open,
      el(
        "p",
        { class: "muted" },
        `${String(st.organisms)} ${st.organisms === 1 ? "organism" : "organisms"}`,
        st.subfolders
          ? ` · ${String(st.subfolders)} ${st.subfolders === 1 ? "subfolder" : "subfolders"}`
          : "",
        ` · ${formatBytes(st.bytes)}`,
      ),
      el(
        "div",
        { class: "dash-actions" },
        this.renameMenu(f),
        this.moveMenu(d, "folder", f.id, f.parentId, async (to) =>
          this.edit({ kind: "moveFolder", folderId: f.id, parentId: to }, `Moved “${f.name}”.`),
        ),
        this.deleteFolderMenu(d, f),
      ),
    );
    card.addEventListener("dragstart", (e) => {
      this.startDrag(e, { kind: "folder", folderId: f.id });
    });
    card.addEventListener("dragend", () => {
      this.dragging = undefined;
    });
    this.dropTarget(card, f.id);
    return card;
  }

  /** itemCard shows one saved organism. */
  private itemCard(d: Dashboard, it: DashboardItem): HTMLElement {
    const name = el(isItalicName(it.rank, it.group) ? "em" : "span", {}, it.name);
    const open = el("button", { type: "button", class: "dash-title" }, name);
    open.addEventListener("click", () => {
      navigate({ name: "taxon", id: it.taxonId, tab: "overview" });
    });
    const size = it.builtIn
      ? `Built into the app${it.entries ? ` (+ ${formatBytes(it.bytes)} from checks)` : ""}`
      : it.entries
        ? `${formatBytes(it.bytes)}${it.sharedBytes ? ` (${formatBytes(it.sharedBytes)} shared with other organisms)` : ""}`
        : "Not saved offline — opens from the internet";
    // Built-in data never changes, so its button opens the Current data tab instead of Refresh.
    const refresh = el(
      "button",
      { type: "button", class: "button small" },
      it.builtIn ? "Current data" : "Refresh",
    );
    refresh.addEventListener("click", () => {
      if (it.builtIn) navigate({ name: "taxon", id: it.taxonId, tab: "current" });
      else this.refresh(it, refresh);
    });
    const card = el(
      "article",
      {
        class: `card dash-card item-card${it.outOfDate ? " out-of-date" : ""}`,
        "aria-label": it.name,
        draggable: "true",
        "data-taxon": String(it.taxonId),
      },
      el(
        "div",
        { class: "dash-card-top" },
        open,
        it.favorite
          ? el("span", { class: "fav-mark", title: "Favorite", "aria-label": "Favorite" }, "★")
          : null,
      ),
      el(
        "div",
        { class: "badges" },
        groupBadge(it.group),
        rankBadge(it.rank),
        it.outOfDate
          ? el(
              "span",
              {
                class: "badge stale",
                title: "Some saved data is past its freshness period. Press Refresh to download it again.",
              },
              "Out of date",
            )
          : null,
      ),
      el(
        "dl",
        { class: "dash-facts" },
        el("dt", {}, "Saved"),
        el(
          "dd",
          {},
          formatDate(it.firstViewedAt),
          el("span", { class: "muted" }, ` · opened ${relativeAge(it.viewedAt)}`),
        ),
        el("dt", {}, "Data from"),
        el(
          "dd",
          {},
          it.builtIn ? `Built in, ${formatDate(it.dataFrom)}` : it.dataFrom ? relativeAge(it.dataFrom) : "—",
        ),
        el("dt", {}, "Coverage"),
        el("dd", {}, coverageText(it)),
        el("dt", {}, "Size"),
        el("dd", {}, size),
      ),
      el(
        "div",
        { class: "dash-actions" },
        refresh,
        this.foldersMenu(d, it),
        this.moveMenu(d, "item", String(it.taxonId), this.folder, async (to) =>
          this.edit(
            { kind: "moveItem", taxonId: it.taxonId, from: this.folder, to },
            to === "" ? `Moved ${it.name} to the top level.` : `Moved ${it.name}.`,
          ),
        ),
        this.deleteItemButton(it),
      ),
    );
    card.addEventListener("dragstart", (e) => {
      this.startDrag(e, { kind: "item", taxonId: it.taxonId, from: this.folder });
    });
    card.addEventListener("dragend", () => {
      this.dragging = undefined;
    });
    return card;
  }

  /** refresh downloads one organism again and reports what happened. */
  private refresh(it: DashboardItem, button: HTMLButtonElement): void {
    if (this.refreshing.has(it.taxonId)) return;
    button.disabled = true;
    button.textContent = "Refreshing…";
    const call = this.backend.refreshOrganism(it.taxonId);
    this.refreshing.set(it.taxonId, call);
    void call.result.then(async (r) => {
      this.refreshing.delete(it.taxonId);
      if (!r.ok) {
        if (r.error.kind !== "canceled")
          this.say(`${it.name} was not refreshed: ${describeError(r.error)} The saved data is unchanged.`);
        button.disabled = false;
        button.textContent = "Refresh";
        return;
      }
      const { refreshed, kept } = r.value;
      this.say(
        kept === 0
          ? `${it.name} refreshed (${String(refreshed)} ${refreshed === 1 ? "response" : "responses"} downloaded).`
          : refreshed === 0
            ? `${it.name}: could not reach the sources, so the saved data was kept.`
            : `${it.name}: ${String(refreshed)} updated; ${String(kept)} kept from the saved copy because the network failed.`,
      );
      await this.load();
      this.onChanged();
    });
  }

  /** nameForm is an inline form for naming a folder. */
  private nameForm(
    label: string,
    initial: string,
    submit: string,
    onSubmit: (name: string) => Promise<boolean>,
  ): HTMLFormElement {
    const max = this.data?.limits.maxFolderName ?? 60;
    const input = el("input", {
      type: "text",
      value: initial,
      maxlength: String(max),
      "aria-label": label,
      required: true,
    });
    const cancel = el("button", { type: "button", class: "button small ghost" }, "Cancel");
    const form = el(
      "form",
      { class: "name-form" },
      input,
      el("button", { type: "submit", class: "button small" }, submit),
      cancel,
    );
    cancel.addEventListener("click", () => {
      form.hidden = true;
    });
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      const name = input.value.trim();
      if (name === "") {
        this.say("A folder needs a name.");
        return;
      }
      void onSubmit(name).then((ok) => {
        if (ok) form.hidden = true;
      });
    });
    form.addEventListener("keydown", (e) => {
      if (e.key === "Escape") form.hidden = true;
    });
    return form;
  }

  /** renameMenu is a Rename button with an inline form. */
  private renameMenu(f: Folder): HTMLElement {
    return this.menu("Rename", "rename", () =>
      this.nameForm(`New name for ${f.name}`, f.name, "Rename", async (name) =>
        this.edit({ kind: "renameFolder", folderId: f.id, name }, `Renamed to “${name}”.`),
      ),
    );
  }

  /** moveMenu lists where a folder or organism can go, as an indented folder tree. */
  private moveMenu(
    d: Dashboard,
    what: "folder" | "item",
    id: string,
    current: string,
    onMove: (to: string) => Promise<boolean>,
  ): HTMLElement {
    return this.menu("Move to…", "move", () => {
      const targets = moveTargets(d, what === "folder" ? id : "", current);
      return el(
        "ul",
        { class: "menu-list", role: "list" },
        ...targets.map((t) => {
          const b = el(
            "button",
            {
              type: "button",
              class: "menu-item",
              disabled: !t.allowed,
              title: t.why || undefined,
              style: `padding-left: ${String(0.5 + t.level)}rem`,
            },
            t.label,
            t.why ? el("span", { class: "muted" }, ` — ${t.why}`) : null,
          );
          b.addEventListener("click", () => {
            void onMove(t.id);
          });
          return el("li", {}, b);
        }),
      );
    });
  }

  /** foldersMenu is a checklist of every folder for one organism. */
  private foldersMenu(d: Dashboard, it: DashboardItem): HTMLElement {
    return this.menu("Folders…", "folders", () => {
      if (d.folders.length === 0)
        return el("p", { class: "muted" }, "Create a folder first with “New folder”.");
      const boxes: HTMLInputElement[] = [];
      const targets = moveTargets(d, "", "").filter((t) => t.id !== "");
      const save = el("button", { type: "submit", class: "button small" }, "Save");
      const form = el(
        "form",
        { class: "folder-checklist" },
        el("p", { class: "muted" }, "Tick every folder this organism belongs in. None = top level."),
        ...targets.map((t) => {
          const box = el("input", { type: "checkbox", value: t.id, checked: it.folderIds.includes(t.id) });
          boxes.push(box);
          return el("label", { style: `padding-left: ${String(t.level - 1)}rem` }, box, ` ${t.label}`);
        }),
        save,
      );
      form.addEventListener("submit", (e) => {
        e.preventDefault();
        const ids = boxes.filter((b) => b.checked).map((b) => b.value);
        void this.edit(
          { kind: "setItemFolders", taxonId: it.taxonId, folderIds: ids },
          `Folders for ${it.name} saved.`,
        );
      });
      return form;
    });
  }

  /** deleteFolderMenu offers the two delete modes and names what "everything" would delete. */
  private deleteFolderMenu(d: Dashboard, f: Folder): HTMLElement {
    return this.menu("Delete…", "delete danger", () => {
      const doomed = wouldDelete(d, f.id);
      const only = el("button", { type: "button", class: "button small" }, "Delete folder only");
      only.addEventListener("click", () => {
        void this.edit(
          { kind: "deleteFolder", folderId: f.id, withContents: false },
          `Folder “${f.name}” deleted. Its organisms were kept.`,
        );
      });
      const everything = el(
        "button",
        { type: "button", class: "button small danger" },
        doomed.length
          ? `Delete folder and ${String(doomed.length)} ${doomed.length === 1 ? "organism" : "organisms"}`
          : "Delete folder and its subfolders",
      );
      everything.addEventListener("click", () => {
        void this.edit(
          { kind: "deleteFolder", folderId: f.id, withContents: true },
          doomed.length
            ? `Deleted “${f.name}” and ${String(doomed.length)} saved ${doomed.length === 1 ? "organism" : "organisms"}.`
            : `Deleted “${f.name}”.`,
        );
      });
      return el(
        "div",
        { class: "delete-choices" },
        el("p", {}, "“Delete folder only” keeps every organism (subfolders move up one level)."),
        only,
        doomed.length
          ? el(
              "p",
              {},
              "“Everything inside” also deletes these saved organisms and their data, because they are in no other folder:",
              el("ul", { class: "doomed" }, ...doomed.map((x) => el("li", {}, x.name))),
            )
          : el(
              "p",
              { class: "muted" },
              "No organism would be deleted: they are all filed in other folders too.",
            ),
        everything,
      );
    });
  }

  /** deleteItemButton deletes on the second click, so it cannot happen by accident. */
  private deleteItemButton(it: DashboardItem): HTMLElement {
    const b = el(
      "button",
      { type: "button", class: "button small ghost danger", "aria-label": `Delete ${it.name}` },
      "Delete",
    );
    let armed = false;
    let timer = 0;
    b.addEventListener("click", () => {
      if (!armed) {
        armed = true;
        b.textContent = "Click again to delete";
        b.classList.add("armed");
        timer = window.setTimeout(() => {
          armed = false;
          b.textContent = "Delete";
          b.classList.remove("armed");
        }, 4000);
        return;
      }
      window.clearTimeout(timer);
      void this.edit(
        { kind: "deleteItems", taxonIds: [it.taxonId] },
        `${it.name} and its saved data were deleted.`,
      );
    });
    return b;
  }

  /** menu is a <details> disclosure whose panel is built when opened. */
  private menu(label: string, kind: string, build: () => HTMLElement): HTMLElement {
    const panel = el("div", { class: "menu-panel" });
    const det = el(
      "details",
      { class: `dash-menu ${kind}` },
      el("summary", { class: "button small ghost" }, label),
      panel,
    );
    det.addEventListener("toggle", () => {
      if (det.open) {
        // Only one menu open at a time keeps the cards readable.
        for (const other of this.root.querySelectorAll<HTMLDetailsElement>("details.dash-menu[open]"))
          if (other !== det) other.open = false;
        const content = build();
        content.hidden = false;
        panel.replaceChildren(content);
        panel.querySelector<HTMLElement>("input, button:not([disabled])")?.focus();
      }
    });
    det.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        det.open = false;
        det.querySelector("summary")?.focus();
      }
    });
    return det;
  }

  /** startDrag records what is being dragged. */
  private startDrag(e: DragEvent, drag: Drag): void {
    this.dragging = drag;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData(DRAG_TYPE, JSON.stringify(drag));
    }
  }

  /** dropTarget makes a folder card or breadcrumb step accept drops. */
  private dropTarget(node: HTMLElement, folderId: string): void {
    const accepts = (): boolean => {
      const drag = this.dragging;
      if (!drag || !this.data) return false;
      if (drag.kind === "item") return folderId !== drag.from;
      return moveTargets(
        this.data,
        drag.folderId,
        this.data.folders.find((f) => f.id === drag.folderId)?.parentId ?? "",
      ).some((t) => t.id === folderId && t.allowed);
    };
    node.addEventListener("dragover", (e) => {
      if (!accepts()) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
      node.classList.add("drop-target");
    });
    node.addEventListener("dragleave", () => {
      node.classList.remove("drop-target");
    });
    node.addEventListener("drop", (e) => {
      node.classList.remove("drop-target");
      const drag = this.dragging;
      const allowed = accepts();
      this.dragging = undefined;
      if (!drag || !allowed) return;
      e.preventDefault();
      if (drag.kind === "item") {
        const it = this.data?.items.find((x) => x.taxonId === drag.taxonId);
        void this.edit(
          { kind: "moveItem", taxonId: drag.taxonId, from: drag.from, to: folderId },
          `Moved ${it?.name ?? "the organism"}.`,
        );
      } else {
        const f = this.data?.folders.find((x) => x.id === drag.folderId);
        void this.edit(
          { kind: "moveFolder", folderId: drag.folderId, parentId: folderId },
          `Moved “${f?.name ?? "the folder"}”.`,
        );
      }
    });
  }
}
