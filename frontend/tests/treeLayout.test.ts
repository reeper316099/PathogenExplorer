import { describe, expect, it } from "vitest";
import fc from "fast-check";
import { collapseBelow, layoutTree, visibleOrder, type TreeInput } from "../src/ui/treeLayout";

/** t builds a test tree quickly. */
function t(id: string, ...children: TreeInput[]): TreeInput {
  return { id, children };
}

/** arbTree builds a random tree: node i (i ≥ 1) picks an earlier node as its parent. */
const arbTree: fc.Arbitrary<TreeInput> = fc.array(fc.nat(), { minLength: 0, maxLength: 60 }).map((picks) => {
  const nodes: TreeInput[] = [{ id: "n0", children: [] }];
  picks.forEach((p, i) => {
    const child: TreeInput = { id: `n${String(i + 1)}`, children: [] };
    nodes[p % nodes.length]?.children.push(child);
    nodes.push(child);
  });
  return nodes[0] ?? { id: "n0", children: [] };
});

describe("tree layout", () => {
  it("places a small tree exactly", () => {
    const tree = t("root", t("a", t("a1"), t("a2")), t("b"));
    const l = layoutTree(tree, new Set(), 100, 10);
    const pos = Object.fromEntries(l.nodes.map((n) => [n.id, [n.x, n.y]]));
    // root is midway between its first child a (y 5) and last child b (y 20).
    expect(pos).toEqual({ root: [0, 12.5], a: [100, 5], a1: [200, 0], a2: [200, 10], b: [100, 20] });
    expect(l.height).toBe(30);
    expect(visibleOrder(l)).toEqual(["a1", "a", "a2", "root", "b"]);
  });

  it("collapsing hides the subtree and makes the node a leaf", () => {
    const tree = t("root", t("a", t("a1"), t("a2")), t("b"));
    const l = layoutTree(tree, new Set(["a"]), 100, 10);
    expect(l.nodes.map((n) => n.id)).toEqual(["root", "a", "b"]);
    expect(l.nodes.find((n) => n.id === "a")?.collapsed).toBe(true);
    expect(collapseBelow(tree, 1)).toEqual(new Set(["a"]));
  });

  it("properties: no overlaps, parents between children, x follows depth", () => {
    fc.assert(
      fc.property(arbTree, fc.array(fc.nat(50)), (tree, picks) => {
        const ids: string[] = [];
        const walk = (n: TreeInput): void => {
          ids.push(n.id);
          n.children.forEach(walk);
        };
        walk(tree);
        const collapsed = new Set(picks.map((p) => ids[p % ids.length] ?? ""));
        const l = layoutTree(tree, collapsed, 50, 10);
        const seen = new Set<string>();
        const byId = new Map(l.nodes.map((n) => [n.id, n]));
        for (const n of l.nodes) {
          const key = `${String(n.x)},${String(n.y)}`;
          expect(seen.has(key)).toBe(false);
          seen.add(key);
          expect(n.x).toBe(n.depth * 50);
          const kids = l.nodes.filter((c) => c.parentId === n.id);
          if (kids.length > 0) {
            const ys = kids.map((c) => c.y);
            expect(n.y).toBeGreaterThanOrEqual(Math.min(...ys));
            expect(n.y).toBeLessThanOrEqual(Math.max(...ys));
          }
          if (n.parentId !== null) expect(byId.get(n.parentId)?.collapsed).toBe(false);
        }
      }),
    );
  });

  it("layout is deterministic", () => {
    fc.assert(
      fc.property(arbTree, (tree) => {
        expect(layoutTree(tree, new Set())).toEqual(layoutTree(tree, new Set()));
      }),
    );
  });
});
