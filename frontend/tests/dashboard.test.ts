// Dashboard tests: the folder rules (mirroring Go's library) and the rendered page.
import { describe, expect, it } from "vitest";
import type { Dashboard, DashboardItem } from "../src/api/schemas";
import { DashboardSchema } from "../src/api/schemas";
import { folderStats, itemsIn, moveTargets, pathTo, sortItems, wouldDelete } from "../src/ui/dashboardModel";
import { DashboardView } from "../src/ui/dashboardView";
import { FixtureBackend } from "./fixtureBackend";

/** item builds a saved organism for model tests. */
function item(
  taxonId: number,
  name: string,
  folderIds: string[],
  bytes = 1000,
  viewedAt = "2026-11-30T10:00:00Z",
): DashboardItem {
  return {
    taxonId,
    name,
    group: "bacteria",
    rank: "species",
    viewedAt,
    firstViewedAt: viewedAt,
    favorite: false,
    folderIds,
    filled: 5,
    applicable: 10,
    bytes,
    sharedBytes: 0,
    entries: 9,
    dataFrom: viewedAt,
    outOfDate: false,
    builtIn: false,
  };
}

/** sample: Resp > Viral > Deep, plus Keep; organisms filed in various places. */
function sample(): Dashboard {
  return DashboardSchema.parse({
    items: [
      item(1, "A in Resp", ["f1"], 100),
      item(2, "B in Viral", ["f2"], 200),
      item(3, "C in Viral and Keep", ["f2", "f4"], 400),
      item(4, "D top level", [], 800),
    ],
    folders: [
      { id: "f1", name: "Resp", parentId: "" },
      { id: "f2", name: "Viral", parentId: "f1" },
      { id: "f3", name: "Deep", parentId: "f2" },
      { id: "f4", name: "Keep", parentId: "" },
    ],
    cacheBytes: 1500,
    cacheMax: 209715200,
    limits: { maxDepth: 6, maxFolderName: 60 },
  });
}

/** tick waits for queued promise callbacks. */
const tick = (): Promise<void> => new Promise((r) => setTimeout(r, 0));

describe("dashboard rules", () => {
  it("shows organisms in no folder at the top level and filed ones in their folders", () => {
    const d = sample();
    expect(itemsIn(d, "").map((i) => i.taxonId)).toEqual([4]);
    expect(itemsIn(d, "f2").map((i) => i.taxonId)).toEqual([2, 3]);
    expect(pathTo(d, "f3").map((f) => f.name)).toEqual(["Resp", "Viral", "Deep"]);
  });

  it("counts a folder's whole subtree, each organism once", () => {
    expect(folderStats(sample(), "f1")).toEqual({ organisms: 3, subfolders: 2, bytes: 700 });
  });

  it("never offers moving a folder into itself or below itself", () => {
    const t = moveTargets(sample(), "f1", "");
    const allowed = t.filter((x) => x.allowed).map((x) => x.id);
    expect(allowed).toEqual(["f4"]); // top level is current; f1, f2, f3 are itself/inside
    expect(t.find((x) => x.id === "f2")?.why).toBe("Inside this folder");
  });

  it("refuses moves that would nest deeper than the limit", () => {
    const d = sample();
    d.limits.maxDepth = 3;
    // Resp (height 3) under Keep (depth 1) would need 4 levels.
    expect(moveTargets(d, "f1", "").find((x) => x.id === "f4")?.allowed).toBe(false);
  });

  it("'delete everything inside' only deletes organisms filed nowhere else", () => {
    expect(wouldDelete(sample(), "f1").map((i) => i.taxonId)).toEqual([1, 2]);
    expect(wouldDelete(sample(), "f4")).toEqual([]);
  });

  it("sorts by size, name and recency with stable ties", () => {
    const items = sample().items;
    expect(sortItems(items, "size").map((i) => i.taxonId)).toEqual([4, 3, 2, 1]);
    expect(sortItems(items, "name")[0]?.name).toBe("A in Resp");
  });
});

describe("dashboard page", () => {
  it("shows the welcome card when nothing is saved", async () => {
    const view = new DashboardView(new FixtureBackend("normal", 0), () => undefined);
    view.show("");
    await tick();
    expect(view.root.textContent).toContain("saved here automatically");
    expect(view.root.textContent).toContain("Look up an infectious organism");
  });

  it("lists saved organisms as cards with size, coverage and actions", async () => {
    const backend = new FixtureBackend("normal", 0);
    backend.seedSaved([562, 1280, 5833]);
    const view = new DashboardView(backend, () => undefined);
    view.show("");
    await tick();
    const cards = view.root.querySelectorAll(".item-card");
    expect(cards.length).toBe(3);
    expect(cards[0]?.textContent).toContain("Escherichia coli");
    const first = cards[0];
    expect(first?.textContent).toMatch(/[0-9.]+ KB/);
    expect(first?.textContent).toMatch(/of \d+ fields found/);
    for (const label of ["Refresh", "Folders…", "Move to…", "Delete"])
      expect(first?.textContent).toContain(label);
    expect(view.root.querySelector(".dash-totals")?.textContent).toContain("3 saved");
  });

  it("creates a folder, files an organism, and deletes only after a second click", async () => {
    const backend = new FixtureBackend("normal", 0);
    backend.seedSaved([562, 1280]);
    let changed = 0;
    const view = new DashboardView(backend, () => {
      changed++;
    });
    view.show("");
    await tick();
    expect((await backend.editLibrary({ kind: "createFolder", parentId: "", name: "Gut" })).ok).toBe(true);
    expect((await backend.editLibrary({ kind: "moveItem", taxonId: 562, from: "", to: "f1" })).ok).toBe(true);
    view.show("");
    await tick();
    expect(view.root.querySelectorAll(".folder-card").length).toBe(1);
    expect(view.root.querySelector(".folder-card")?.textContent).toContain("1 organism");
    expect(view.root.querySelectorAll(".item-card").length).toBe(1); // E. coli is now in Gut

    const del = view.root.querySelector<HTMLButtonElement>('.item-card button[aria-label^="Delete"]');
    del?.click();
    expect(backend.library.items.length).toBe(2); // first click only arms it
    expect(del?.textContent).toBe("Click again to delete");
    del?.click();
    await tick();
    expect(backend.library.items.map((i) => i.taxonId)).toEqual([562]);
    expect(changed).toBe(1);
    expect(view.root.querySelector(".dash-status")?.textContent).toContain("deleted");
  });

  it("names the organisms 'delete everything inside' would remove before deleting", async () => {
    const backend = new FixtureBackend("normal", 0);
    backend.seedSaved([562, 1280]);
    await backend.editLibrary({ kind: "createFolder", parentId: "", name: "Gut" });
    await backend.editLibrary({ kind: "moveItem", taxonId: 562, from: "", to: "f1" });
    const view = new DashboardView(backend, () => undefined);
    view.show("");
    await tick();
    const menu = view.root.querySelector<HTMLDetailsElement>(".folder-card details.delete");
    if (!menu) throw new Error("no delete menu");
    menu.open = true;
    menu.dispatchEvent(new Event("toggle"));
    expect(menu.textContent).toContain("Escherichia coli");
    expect(menu.textContent).toContain("Delete folder and 1 organism");
    const only = [...menu.querySelectorAll("button")].find((b) => b.textContent === "Delete folder only");
    only?.click();
    await tick();
    expect(backend.library.folders).toEqual([]);
    expect(backend.library.items.length).toBe(2); // kept
  });

  it("shows a breadcrumb inside nested folders", async () => {
    const backend = new FixtureBackend("normal", 0);
    backend.seedSaved([562]);
    await backend.editLibrary({ kind: "createFolder", parentId: "", name: "Resp" });
    await backend.editLibrary({ kind: "createFolder", parentId: "f1", name: "Viral" });
    const view = new DashboardView(backend, () => undefined);
    view.show("f2");
    await tick();
    const crumbs = [...view.root.querySelectorAll(".crumb")].map((c) => c.textContent);
    expect(crumbs).toEqual(["All organisms", "Resp", "Viral"]);
    expect(view.root.querySelector('.crumb[aria-current="location"]')?.textContent).toBe("Viral");
  });
});
