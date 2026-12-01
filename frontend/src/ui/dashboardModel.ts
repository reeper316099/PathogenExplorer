// Pure helpers for the dashboard: what is inside a folder, folder sizes, where a folder may move,
// and what "delete folder and everything inside" would delete. Go applies and re-checks every
// rule; these only decide what to show and what to ask before sending a change.
import type { Dashboard, DashboardItem, Folder } from "../api/schemas";

/** SortKey orders the organism cards. */
export type SortKey = "recent" | "name" | "size" | "group";

/** folderById indexes folders. */
export function folderById(d: Dashboard): Map<string, Folder> {
  return new Map(d.folders.map((f) => [f.id, f]));
}

/** pathTo is the chain of folders from the top level down to id (empty for the top level). */
export function pathTo(d: Dashboard, id: string): Folder[] {
  const byId = folderById(d);
  const out: Folder[] = [];
  for (let cur = byId.get(id); cur; cur = byId.get(cur.parentId)) {
    out.unshift(cur);
    if (out.length > 64) break; // defensive: Go never stores cycles
  }
  return out;
}

/** childFolders are the folders directly inside parent ("" = top level), by name. */
export function childFolders(d: Dashboard, parent: string): Folder[] {
  return d.folders
    .filter((f) => f.parentId === parent)
    .sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
}

/** subtree is the folder and everything below it. */
export function subtree(d: Dashboard, id: string): Set<string> {
  const out = new Set([id]);
  let grew = true;
  while (grew) {
    grew = false;
    for (const f of d.folders)
      if (!out.has(f.id) && out.has(f.parentId)) {
        out.add(f.id);
        grew = true;
      }
  }
  return out;
}

/** itemsIn are the organisms shown in a folder; at the top level, those in no folder. */
export function itemsIn(d: Dashboard, folder: string): DashboardItem[] {
  return d.items.filter((it) => (folder === "" ? it.folderIds.length === 0 : it.folderIds.includes(folder)));
}

/** FolderStats summarizes a folder including its subfolders (each organism counted once). */
export interface FolderStats {
  organisms: number;
  subfolders: number;
  bytes: number;
}

/** folderStats counts organisms and bytes in a folder's whole subtree. */
export function folderStats(d: Dashboard, id: string): FolderStats {
  const tree = subtree(d, id);
  const items = d.items.filter((it) => it.folderIds.some((f) => tree.has(f)));
  return {
    organisms: items.length,
    subfolders: tree.size - 1,
    bytes: items.reduce((n, it) => n + it.bytes, 0),
  };
}

/** depth is 1 for a top-level folder. */
export function depth(d: Dashboard, id: string): number {
  return pathTo(d, id).length;
}

/** height is how many levels a folder's subtree spans (1 with no subfolders). */
export function height(d: Dashboard, id: string): number {
  const kids = d.folders.filter((f) => f.parentId === id);
  return 1 + Math.max(0, ...kids.map((k) => height(d, k.id)));
}

/** MoveTarget is a place a folder or organism could be moved to. */
export interface MoveTarget {
  id: string; // "" = top level
  label: string;
  level: number; // indentation
  allowed: boolean;
  why: string; // reason when not allowed
}

/** moveTargets lists every folder (as an indented tree) plus the top level, saying which ones
 * accept the folder being moved (not itself or its subfolders, not too deep). For an organism
 * (folderId ""), every folder is allowed. */
export function moveTargets(d: Dashboard, folderId: string, current: string): MoveTarget[] {
  const blocked = folderId === "" ? new Set<string>() : subtree(d, folderId);
  const h = folderId === "" ? 0 : height(d, folderId);
  const out: MoveTarget[] = [
    {
      id: "",
      label: "All organisms (top level)",
      level: 0,
      allowed: current !== "",
      why: current === "" ? "Already here" : "",
    },
  ];
  const walk = (parent: string, level: number): void => {
    for (const f of childFolders(d, parent)) {
      let why = "";
      if (blocked.has(f.id)) why = f.id === folderId ? "This folder" : "Inside this folder";
      else if (f.id === current) why = "Already here";
      else if (folderId !== "" && depth(d, f.id) + h > d.limits.maxDepth)
        why = `Would nest more than ${String(d.limits.maxDepth)} levels`;
      out.push({ id: f.id, label: f.name, level, allowed: why === "", why });
      walk(f.id, level + 1);
    }
  };
  walk("", 1);
  return out;
}

/** wouldDelete lists the organisms "delete folder and everything inside" removes: those filed
 * somewhere in the folder's subtree and in no folder outside it. */
export function wouldDelete(d: Dashboard, id: string): DashboardItem[] {
  const tree = subtree(d, id);
  return d.items.filter(
    (it) => it.folderIds.some((f) => tree.has(f)) && it.folderIds.every((f) => tree.has(f)),
  );
}

/** sortItems orders cards; ties fall back to name so the order is stable. */
export function sortItems(items: DashboardItem[], key: SortKey): DashboardItem[] {
  const byName = (a: DashboardItem, b: DashboardItem): number =>
    a.name.localeCompare(b.name, undefined, { sensitivity: "base" });
  const out = [...items];
  switch (key) {
    case "recent":
      return out.sort((a, b) => b.viewedAt.localeCompare(a.viewedAt) || byName(a, b));
    case "name":
      return out.sort(byName);
    case "size":
      return out.sort((a, b) => b.bytes - a.bytes || byName(a, b));
    case "group":
      return out.sort((a, b) => a.group.localeCompare(b.group) || byName(a, b));
  }
}

/** coverageText is "7 of 10 fields" or a plain note when nothing applies. */
export function coverageText(it: DashboardItem): string {
  if (it.applicable === 0) return "Coverage not measured yet";
  return `${String(it.filled)} of ${String(it.applicable)} fields found`;
}
