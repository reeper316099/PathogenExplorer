// Hash-based router. The URL hash holds the whole view state, so the browser history gives
// back/forward for free (Alt+Left/Right, mouse buttons) and every view is a plain string.
import type { Group } from "./api/schemas";

/** Profile tabs. */
export const TABS = ["overview", "genome", "biology", "disease", "treatment", "current"] as const;
export type Tab = (typeof TABS)[number];

/** Browse tabs. */
export const BROWSE_TABS = ["groups", "lists", "tree"] as const;
export type BrowseTab = (typeof BROWSE_TABS)[number];

/** Route is every screen the app can show. */
export type Route =
  | { name: "home"; folder: string } // the dashboard; folder "" = top level
  | { name: "search"; q: string; group: Group | "" }
  | { name: "taxon"; id: number; tab: Tab }
  | { name: "compare"; a: number | null; b: number | null }
  | { name: "browse"; tab: BrowseTab }
  | { name: "about" };

const groups = new Set(["bacteria", "virus", "fungus", "protozoan", "helminth", "other"]);

/** parseRoute reads a hash such as "#/taxon/562/genome" or "#/search?q=yeast&group=fungus". */
export function parseRoute(hash: string): Route {
  const h = hash.replace(/^#/, "");
  const [path = "", query = ""] = h.split("?", 2);
  const parts = path.split("/").filter(Boolean);
  const params = new URLSearchParams(query);
  if (parts[0] === "taxon" && parts[1] !== undefined && /^[0-9]{1,10}$/.test(parts[1])) {
    const id = Number(parts[1]);
    const tab = (TABS as readonly string[]).includes(parts[2] ?? "") ? (parts[2] as Tab) : "overview";
    if (id > 0) return { name: "taxon", id, tab };
  }
  if (parts[0] === "search") {
    const g = params.get("group") ?? "";
    return { name: "search", q: params.get("q") ?? "", group: groups.has(g) ? (g as Group) : "" };
  }
  if (parts[0] === "about") return { name: "about" };
  if (parts[0] === "folder" && parts[1] !== undefined && /^f[0-9]{1,6}$/.test(parts[1]))
    return { name: "home", folder: parts[1] };
  if (parts[0] === "browse") {
    const t = parts[1] ?? "groups";
    return {
      name: "browse",
      tab: (BROWSE_TABS as readonly string[]).includes(t) ? (t as BrowseTab) : "groups",
    };
  }
  if (parts[0] === "compare") {
    const id = (k: string): number | null => {
      const v = params.get(k) ?? "";
      return /^[0-9]{1,10}$/.test(v) && Number(v) > 0 ? Number(v) : null;
    };
    return { name: "compare", a: id("a"), b: id("b") };
  }
  return { name: "home", folder: "" };
}

/** formatRoute is the inverse of parseRoute. */
export function formatRoute(r: Route): string {
  switch (r.name) {
    case "home":
      return r.folder ? `#/folder/${r.folder}` : "#/";
    case "about":
      return "#/about";
    case "browse":
      return `#/browse/${r.tab}`;
    case "taxon":
      return `#/taxon/${String(r.id)}/${r.tab}`;
    case "compare": {
      const p = new URLSearchParams();
      if (r.a !== null) p.set("a", String(r.a));
      if (r.b !== null) p.set("b", String(r.b));
      const q = p.toString();
      return q ? `#/compare?${q}` : "#/compare";
    }
    case "search": {
      const p = new URLSearchParams({ q: r.q });
      if (r.group) p.set("group", r.group);
      return `#/search?${p.toString()}`;
    }
  }
}

/** navigate changes the hash (adding a history entry) unless it is already current. */
export function navigate(r: Route, replace = false): void {
  const h = formatRoute(r);
  if (location.hash === h) return;
  if (replace) history.replaceState(null, "", h);
  else location.hash = h;
  if (replace) window.dispatchEvent(new HashChangeEvent("hashchange"));
}
