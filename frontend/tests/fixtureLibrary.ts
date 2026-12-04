// In-memory saved-organisms library for the test double. It follows the same rules as Go's
// internal/library (which has its own unit tests): organisms are saved when opened, newest
// first; folders nest up to MAX_DEPTH levels with unique sibling names; an organism can be in
// several folders; "delete folder only" lifts subfolders and keeps organisms; "everything inside"
// also deletes organisms that are in no folder outside it.
import { fail, ok, type Result } from "../src/api/backend";
import type { Dashboard, DashboardItem, Folder, LibraryOp, Profile } from "../src/api/schemas";

const MAX_DEPTH = 6;
const MAX_NAME = 60;

/** Fake but stable size for an organism's saved data. */
export function fakeBytes(taxonId: number): number {
  return 40_000 + (taxonId % 97) * 1_300;
}

/** FixtureLibrary holds saved organisms and folders. */
export class FixtureLibrary {
  items: DashboardItem[] = [];
  folders: Folder[] = [];
  private next = 1;

  /** save mirrors AddViewed: upsert at the front, keeping folders and the favorite flag. */
  save(p: Profile, now: Date): void {
    const at = now.toISOString().replace(/\.\d+Z$/, "Z");
    const old = this.items.find((i) => i.taxonId === p.taxonId);
    const item: DashboardItem = {
      taxonId: p.taxonId,
      name: p.scientificName.value,
      group: p.group,
      rank: p.rank,
      viewedAt: at,
      firstViewedAt: old?.firstViewedAt ?? at,
      favorite: old?.favorite ?? false,
      folderIds: old?.folderIds ?? [],
      filled: p.coverage.filled,
      applicable: p.coverage.applicable,
      bytes: fakeBytes(p.taxonId),
      sharedBytes: 0,
      entries: 9,
      dataFrom: old?.dataFrom ?? at,
      outOfDate: old?.outOfDate ?? false,
      builtIn: false,
    };
    this.items = [item, ...this.items.filter((i) => i.taxonId !== p.taxonId)];
  }

  /** dashboard is what GetDashboard returns. */
  dashboard(): Dashboard {
    const cacheBytes = this.items.reduce((n, i) => n + i.bytes, 0);
    return {
      items: this.items.map((i) => ({ ...i, folderIds: [...i.folderIds] })),
      folders: this.folders.map((f) => ({ ...f })),
      cacheBytes,
      cacheMax: 200 * 1024 * 1024,
      limits: { maxDepth: MAX_DEPTH, maxFolderName: MAX_NAME },
    };
  }

  private depth(id: string): number {
    let d = 0;
    for (let cur = id; cur !== ""; cur = this.folders.find((f) => f.id === cur)?.parentId ?? "") d++;
    return d;
  }

  private height(id: string): number {
    const kids = this.folders.filter((f) => f.parentId === id);
    return 1 + Math.max(0, ...kids.map((k) => this.height(k.id)));
  }

  private subtree(id: string): Set<string> {
    const out = new Set([id]);
    let grew = true;
    while (grew) {
      grew = false;
      for (const f of this.folders)
        if (!out.has(f.id) && out.has(f.parentId)) {
          out.add(f.id);
          grew = true;
        }
    }
    return out;
  }

  private exists(id: string): boolean {
    return this.folders.some((f) => f.id === id);
  }

  private taken(parent: string, name: string, except = ""): boolean {
    return this.folders.some(
      (f) => f.parentId === parent && f.id !== except && f.name.toLowerCase() === name.toLowerCase(),
    );
  }

  /** apply runs one EditLibrary change; returns the removed organisms on success. */
  apply(op: LibraryOp): Result<number[]> {
    const bad = (m: string): Result<number[]> => fail("invalid_argument", m);
    const name = "name" in op ? op.name.trim() : "";
    if ("name" in op && (name === "" || name.length > MAX_NAME))
      return bad("Folder names need 1–60 characters.");
    switch (op.kind) {
      case "createFolder": {
        if (op.parentId !== "" && !this.exists(op.parentId)) return bad("That folder no longer exists.");
        if (op.parentId !== "" && this.depth(op.parentId) + 1 > MAX_DEPTH)
          return bad(`Folders can be nested at most ${String(MAX_DEPTH)} levels deep.`);
        if (this.taken(op.parentId, name)) return bad(`A folder called “${name}” is already here.`);
        this.folders.push({ id: `f${String(this.next++)}`, name, parentId: op.parentId });
        return ok([]);
      }
      case "renameFolder": {
        const f = this.folders.find((x) => x.id === op.folderId);
        if (!f) return bad("That folder no longer exists.");
        if (this.taken(f.parentId, name, f.id)) return bad(`A folder called “${name}” is already here.`);
        f.name = name;
        return ok([]);
      }
      case "moveFolder": {
        const f = this.folders.find((x) => x.id === op.folderId);
        if (!f || (op.parentId !== "" && !this.exists(op.parentId)))
          return bad("That folder no longer exists.");
        if (this.subtree(f.id).has(op.parentId)) return bad("A folder cannot be moved into itself.");
        const pd = op.parentId === "" ? 0 : this.depth(op.parentId);
        if (pd + this.height(f.id) > MAX_DEPTH)
          return bad(`That would nest folders more than ${String(MAX_DEPTH)} levels deep.`);
        if (this.taken(op.parentId, f.name, f.id))
          return bad(`A folder called “${f.name}” is already there.`);
        f.parentId = op.parentId;
        return ok([]);
      }
      case "deleteFolder": {
        const f = this.folders.find((x) => x.id === op.folderId);
        if (!f) return bad("That folder no longer exists.");
        const gone = op.withContents ? this.subtree(f.id) : new Set([f.id]);
        this.folders = this.folders.filter((x) => !gone.has(x.id));
        for (const x of this.folders)
          if (x.parentId === f.id) {
            x.parentId = f.parentId;
            if (this.taken(x.parentId, x.name, x.id)) x.name = `${x.name} (2)`;
          }
        const removed: number[] = [];
        this.items = this.items.filter((it) => {
          const was = it.folderIds.some((id) => gone.has(id));
          it.folderIds = it.folderIds.filter((id) => !gone.has(id));
          if (op.withContents && was && it.folderIds.length === 0) {
            removed.push(it.taxonId);
            return false;
          }
          return true;
        });
        return ok(removed);
      }
      case "setItemFolders": {
        const it = this.items.find((x) => x.taxonId === op.taxonId);
        if (!it) return bad("That organism is not saved.");
        if (op.folderIds.some((id) => !this.exists(id))) return bad("That folder no longer exists.");
        it.folderIds = [...new Set(op.folderIds)].sort();
        return ok([]);
      }
      case "moveItem": {
        const it = this.items.find((x) => x.taxonId === op.taxonId);
        if (!it) return bad("That organism is not saved.");
        if ((op.from !== "" && !this.exists(op.from)) || (op.to !== "" && !this.exists(op.to)))
          return bad("That folder no longer exists.");
        const list = it.folderIds.filter((id) => id !== op.from);
        if (op.to !== "" && !list.includes(op.to)) list.push(op.to);
        it.folderIds = list.sort();
        return ok([]);
      }
      case "deleteItems": {
        if (op.taxonIds.length === 0) return bad("Choose at least one organism.");
        if (op.taxonIds.some((id) => !this.items.some((x) => x.taxonId === id)))
          return bad("That organism is not saved.");
        this.items = this.items.filter((x) => !op.taxonIds.includes(x.taxonId));
        return ok(op.taxonIds);
      }
    }
  }
}
