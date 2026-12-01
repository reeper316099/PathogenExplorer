// Lineage tree layout, written from scratch (no layout library).
//
// The idea is a left-to-right dendrogram:
//   - x is the depth: x = depth × dx.
//   - Visible leaves are placed one per row, in tree order: y = leafIndex × dy.
//   - A parent is centered between its first and last visible child: y = (yFirst + yLast) / 2.
// A post-order walk (children before parent) gives every node its y. Collapsing a node hides its
// subtree, which turns that node into a leaf. Because leaves get distinct rows and a parent's row
// lies within its children's span, no two visible nodes can overlap, which is checked by property tests.

/** TreeInput is the minimal shape the layout needs. */
export interface TreeInput {
  id: string;
  children: TreeInput[];
}

/** Placed is one visible node with its position. */
export interface Placed {
  id: string;
  depth: number;
  x: number;
  y: number;
  parentId: string | null;
  hasChildren: boolean;
  collapsed: boolean;
}

/** Layout is the result: visible nodes in tree (pre-)order, plus the drawing size. */
export interface Layout {
  nodes: Placed[];
  width: number;
  height: number;
}

/** layoutTree positions every visible node; collapsed holds the ids whose subtrees are hidden. */
export function layoutTree(root: TreeInput, collapsed: ReadonlySet<string>, dx = 180, dy = 28): Layout {
  const nodes: Placed[] = [];
  let leafRow = 0;
  let maxDepth = 0;

  /** visit places node and its visible descendants, returning the node's y. */
  const visit = (n: TreeInput, depth: number, parentId: string | null): number => {
    const isCollapsed = collapsed.has(n.id);
    const placed: Placed = {
      id: n.id,
      depth,
      x: depth * dx,
      y: 0,
      parentId,
      hasChildren: n.children.length > 0,
      collapsed: isCollapsed && n.children.length > 0,
    };
    nodes.push(placed); // pre-order position, so keyboard order follows the drawing top-down
    maxDepth = Math.max(maxDepth, depth);
    if (n.children.length === 0 || isCollapsed) {
      placed.y = leafRow * dy;
      leafRow++;
      return placed.y;
    }
    let first = Number.NaN;
    let last = 0;
    for (const c of n.children) {
      const y = visit(c, depth + 1, n.id);
      if (Number.isNaN(first)) first = y;
      last = y;
    }
    placed.y = (first + last) / 2;
    return placed.y;
  };

  visit(root, 0, null);
  return { nodes, width: (maxDepth + 1) * dx, height: Math.max(1, leafRow) * dy };
}

/** visibleOrder lists visible node ids top to bottom (for Up/Down keyboard navigation). */
export function visibleOrder(layout: Layout): string[] {
  return [...layout.nodes].sort((a, b) => a.y - b.y || a.depth - b.depth).map((n) => n.id);
}

/** collapseBelow returns the ids of all nodes deeper than maxDepth that have children (initial state). */
export function collapseBelow(root: TreeInput, maxDepth: number): Set<string> {
  const out = new Set<string>();
  const walk = (n: TreeInput, depth: number): void => {
    if (depth >= maxDepth && n.children.length > 0) out.add(n.id);
    for (const c of n.children) walk(c, depth + 1);
  };
  walk(root, 0);
  return out;
}
