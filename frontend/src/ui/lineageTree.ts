// Lineage tree view: an SVG drawing laid out by treeLayout.ts, with collapsible nodes, keyboard
// navigation (ARIA tree pattern), zoom and pan, and a nested-list text fallback.
// Keys: Up/Down move between visible nodes; Right expands (or moves to the first child);
// Left collapses (or moves to the parent); Enter opens the organism's profile (curated organisms)
// or toggles the node; Home/End jump to the first/last node.
import type { TreeNode } from "../api/schemas";
import { navigate } from "../router";
import { el } from "./dom";
import { isItalicName } from "./format";
import { collapseBelow, layoutTree, visibleOrder, type Layout, type TreeInput } from "./treeLayout";

const SVG_NS = "http://www.w3.org/2000/svg";

/** svgEl creates an SVG element with attributes. */
function svgEl<K extends keyof SVGElementTagNameMap>(
  tag: K,
  attrs: Record<string, string>,
): SVGElementTagNameMap[K] {
  const n = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, v);
  return n;
}

/** idOf gives each node a stable string id ("t562"; the virtual root is "root"). */
function idOf(n: TreeNode): string {
  return n.taxonId === 0 ? "root" : `t${String(n.taxonId)}`;
}

/** toInput adapts TreeNode to the layout's minimal shape and indexes nodes by id. */
function toInput(n: TreeNode, index: Map<string, TreeNode>): TreeInput {
  index.set(idOf(n), n);
  return { id: idOf(n), children: n.children.map((c) => toInput(c, index)) };
}

/** LineageTree owns the tree view state (collapsed set, focus, zoom/pan). */
export class LineageTree {
  readonly root: HTMLElement;
  private readonly index = new Map<string, TreeNode>();
  private readonly input: TreeInput;
  private collapsed: Set<string>;
  private focusId = "root";
  private scale = 1;
  private pan = { x: 20, y: 20 };
  private layout: Layout | undefined;
  private readonly host: HTMLElement;
  private asList = false;

  /** constructor builds the toolbar and draws the initial tree (two levels open). */
  constructor(private readonly tree: TreeNode) {
    this.input = toInput(tree, this.index);
    this.collapsed = collapseBelow(this.input, 2);
    this.host = el("div", { class: "tree-host" });
    const btn = (label: string, aria: string, fn: () => void): HTMLElement => {
      const b = el("button", { type: "button", class: "chip", "aria-label": aria }, label);
      b.addEventListener("click", fn);
      return b;
    };
    const toggleList = btn("Show as list", "Switch between the tree drawing and a text list", () => {
      this.asList = !this.asList;
      toggleList.textContent = this.asList ? "Show as tree" : "Show as list";
      this.draw();
    });
    this.root = el(
      "div",
      { class: "lineage-tree" },
      el(
        "div",
        { class: "chips tree-toolbar" },
        btn("+", "Zoom in", () => {
          this.zoom(1.25);
        }),
        btn("−", "Zoom out", () => {
          this.zoom(0.8);
        }),
        btn("Reset view", "Reset zoom and pan", () => {
          this.scale = 1;
          this.pan = { x: 20, y: 20 };
          this.draw();
        }),
        btn("Expand all", "Expand every node", () => {
          this.collapsed = new Set();
          this.draw();
        }),
        btn("Collapse", "Collapse to two levels", () => {
          this.collapsed = collapseBelow(this.input, 2);
          this.draw();
        }),
        toggleList,
      ),
      el(
        "p",
        { class: "muted" },
        "Built only from NCBI lineages stored with the curated list. Highlighted names are organisms from the list; press Enter or click them to open their profile. Use the arrow keys to move; Ctrl + wheel zooms; drag to pan.",
      ),
      this.host,
    );
    this.draw();
  }

  /** zoom multiplies the scale within sensible bounds. */
  private zoom(f: number): void {
    this.scale = Math.min(3, Math.max(0.3, this.scale * f));
    this.draw();
  }

  /** toggle expands or collapses a node with children. */
  private toggle(id: string): void {
    const n = this.index.get(id);
    if (!n || n.children.length === 0) return;
    if (this.collapsed.has(id)) this.collapsed.delete(id);
    else this.collapsed.add(id);
    this.draw();
  }

  /** activate opens a curated organism's profile, otherwise toggles the node. */
  private activate(id: string): void {
    const n = this.index.get(id);
    if (n?.inSeed) navigate({ name: "taxon", id: n.taxonId, tab: "overview" });
    else this.toggle(id);
  }

  /** draw renders either the SVG tree or the list fallback. */
  private draw(): void {
    if (this.asList) {
      this.host.replaceChildren(this.listView(this.tree));
      return;
    }
    const layout = layoutTree(this.input, this.collapsed, 200, 30);
    this.layout = layout;
    const width = Math.max(900, layout.width + 260);
    const height = Math.max(400, layout.height + 40);
    const svg = svgEl("svg", {
      class: "tree-svg",
      viewBox: `0 0 ${String(width)} ${String(Math.min(height, 2400))}`,
      role: "tree",
      "aria-label": "Lineage tree of the curated organisms",
    });
    const g = svgEl("g", {
      transform: `translate(${String(this.pan.x)} ${String(this.pan.y)}) scale(${String(this.scale)})`,
    });
    const pos = new Map(layout.nodes.map((n) => [n.id, n]));
    for (const n of layout.nodes) {
      const p = n.parentId === null ? undefined : pos.get(n.parentId);
      if (p) {
        const midX = p.x + (n.x - p.x) / 2;
        g.append(
          svgEl("path", {
            class: "tree-edge",
            d: `M${String(p.x)},${String(p.y)} H${String(midX)} V${String(n.y)} H${String(n.x)}`,
            fill: "none",
          }),
        );
      }
    }
    for (const n of layout.nodes) {
      const data = this.index.get(n.id);
      if (!data) continue;
      const node = svgEl("g", {
        class: `tree-node${data.inSeed ? " in-seed" : ""}${n.id === this.focusId ? " focused" : ""}`,
        transform: `translate(${String(n.x)} ${String(n.y)})`,
        role: "treeitem",
        tabindex: n.id === this.focusId ? "0" : "-1",
        "aria-level": String(n.depth + 1),
        "aria-label": `${data.name}, ${data.rank}, ${String(data.count)} curated organism${data.count === 1 ? "" : "s"}${data.inSeed ? ", opens profile" : ""}`,
        "data-id": n.id,
      });
      if (n.hasChildren) node.setAttribute("aria-expanded", String(!n.collapsed));
      node.append(svgEl("circle", { r: "6", class: n.collapsed ? "collapsed" : "" }));
      const label = svgEl("text", {
        x: "10",
        y: "4",
        class: isItalicName(data.rank, data.group) ? "italic" : "",
      });
      label.textContent = data.name;
      const meta = svgEl("text", { x: "10", y: "16", class: "tree-meta" });
      meta.textContent = `${data.rank} · ${String(data.count)}${n.collapsed ? " ▸" : ""}`;
      node.append(label, meta);
      node.addEventListener("click", () => {
        this.focusId = n.id;
        if (n.hasChildren && !data.inSeed) this.toggle(n.id);
        else this.activate(n.id);
      });
      g.append(node);
    }
    svg.append(g);
    svg.addEventListener("keydown", (e) => {
      this.onKey(e);
    });
    svg.addEventListener("wheel", (e) => {
      if (!e.ctrlKey && !e.metaKey) return;
      e.preventDefault();
      this.zoom(e.deltaY < 0 ? 1.1 : 0.9);
    });
    let drag: { x: number; y: number } | undefined;
    svg.addEventListener("pointerdown", (e) => {
      if ((e.target as Element).closest(".tree-node")) return;
      drag = { x: e.clientX - this.pan.x, y: e.clientY - this.pan.y };
    });
    svg.addEventListener("pointermove", (e) => {
      if (!drag) return;
      this.pan = { x: e.clientX - drag.x, y: e.clientY - drag.y };
      g.setAttribute(
        "transform",
        `translate(${String(this.pan.x)} ${String(this.pan.y)}) scale(${String(this.scale)})`,
      );
    });
    svg.addEventListener("pointerup", () => {
      drag = undefined;
    });
    this.host.replaceChildren(svg);
  }

  /** onKey implements the ARIA tree keyboard pattern. */
  private onKey(e: KeyboardEvent): void {
    if (!this.layout) return;
    const order = visibleOrder(this.layout);
    const i = order.indexOf(this.focusId);
    const node = this.layout.nodes.find((n) => n.id === this.focusId);
    let next = this.focusId;
    switch (e.key) {
      case "ArrowDown":
        next = order[Math.min(order.length - 1, i + 1)] ?? next;
        break;
      case "ArrowUp":
        next = order[Math.max(0, i - 1)] ?? next;
        break;
      case "Home":
        // ARIA tree pattern: Home/End go to the first/last node in tree order (the root first).
        next = this.layout.nodes[0]?.id ?? next;
        break;
      case "End":
        next = this.layout.nodes[this.layout.nodes.length - 1]?.id ?? next;
        break;
      case "ArrowRight":
        if (node?.collapsed) {
          this.toggle(node.id);
        } else {
          next = this.layout.nodes.find((n) => n.parentId === this.focusId)?.id ?? next;
        }
        break;
      case "ArrowLeft":
        if (node?.hasChildren && !node.collapsed) this.toggle(node.id);
        else next = node?.parentId ?? next;
        break;
      case "Enter":
      case " ":
        this.activate(this.focusId);
        break;
      default:
        return;
    }
    e.preventDefault();
    this.focusId = next;
    this.draw();
    this.host.querySelector<SVGGElement>(`[data-id="${next}"]`)?.focus();
  }

  /** listView is the text fallback: nested <details> lists with the same data. */
  private listView(n: TreeNode): HTMLElement {
    const label = el(
      "span",
      {},
      el(isItalicName(n.rank, n.group) ? "em" : "span", {}, n.name),
      el("span", { class: "muted" }, ` — ${n.rank}, ${String(n.count)} curated`),
    );
    if (n.inSeed) {
      const open = el("button", { type: "button", class: "link" }, "open profile");
      open.addEventListener("click", () => {
        navigate({ name: "taxon", id: n.taxonId, tab: "overview" });
      });
      label.append(" ", open);
    }
    if (n.children.length === 0) return el("li", {}, label);
    const d = el(
      "details",
      n.taxonId === 0 ? { open: true } : {},
      el("summary", {}, label),
      el("ul", { class: "tree-list" }, ...n.children.map((c) => this.listView(c))),
    );
    return n.taxonId === 0 ? el("ul", { class: "tree-list" }, el("li", {}, d)) : el("li", {}, d);
  }
}
