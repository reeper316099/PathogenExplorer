// Milestone C tests: browse/tree data contract, print document completeness.
import { describe, expect, it } from "vitest";
import { BrowseSchema, TreeNodeSchema } from "../src/api/schemas";
import { LineageTree } from "../src/ui/lineageTree";
import { buildPrintDocument } from "../src/ui/printView";
import { BANNER } from "../src/ui/treatmentTab";
import { FixtureBackend, loadProfiles } from "./fixtureBackend";
import browseJSON from "./data/browse.json";
import treeJSON from "./data/tree.json";

describe("browse and tree data from Go validate", () => {
  it("browse overview states its basis and counts add up", () => {
    const b = BrowseSchema.parse(browseJSON);
    expect(b.basis).toContain("not every species");
    expect(b.groups.reduce((n, g) => n + g.count, 0)).toBe(b.total);
    for (const l of b.lists) expect(l.citation.length).toBeGreaterThan(10);
  });
  it("tree root counts every curated organism and every in-seed node is reachable", () => {
    const t = TreeNodeSchema.parse(treeJSON);
    let inSeed = 0;
    const walk = (n: typeof t): void => {
      if (n.inSeed) inSeed++;
      n.children.forEach(walk);
    };
    walk(t);
    expect(t.count).toBe(BrowseSchema.parse(browseJSON).total);
    expect(inSeed).toBe(t.count);
  });
  it("renders an accessible SVG tree and a list fallback", () => {
    const view = new LineageTree(TreeNodeSchema.parse(treeJSON));
    const svg = view.root.querySelector('svg[role="tree"]');
    expect(svg).not.toBeNull();
    expect(view.root.querySelectorAll('[role="treeitem"]').length).toBeGreaterThan(3);
    expect(view.root.querySelector('[role="treeitem"][tabindex="0"]')).not.toBeNull();
  });
});

describe("print document (PDF export)", () => {
  it("contains every section, the treatment banner and the citation, for every profile", () => {
    const backend = new FixtureBackend("normal", 0);
    for (const p of loadProfiles().values()) {
      const doc = buildPrintDocument(backend, p, "CITE");
      const headings = [...doc.querySelectorAll(".print-part > h2")].map((h) => h.textContent);
      expect(headings).toEqual([
        "Overview",
        "Genome",
        "Biology",
        "Disease & Spread",
        "Treatment & Prevention",
      ]);
      expect(doc.textContent).toContain(BANNER);
      expect(doc.textContent).toContain("CITE");
      expect(doc.textContent).toContain("Educational reference only. Not medical advice.");
    }
  });
});
