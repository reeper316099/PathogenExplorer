// Milestone B tests over all 19 profiles Go built from recorded fixtures.
import { describe, expect, it } from "vitest";
import { biologyTab } from "../src/ui/biologyTab";
import { CompareView, STATUS_TEXT } from "../src/ui/compareView";
import { diseaseTab } from "../src/ui/diseaseTab";
import { groupBySource } from "../src/ui/sourcesDrawer";
import { BANNER, treatmentTab } from "../src/ui/treatmentTab";
import { FixtureBackend, loadComparisons, loadProfiles } from "./fixtureBackend";

const backend = new FixtureBackend("normal", 0);
const profiles = [...loadProfiles().values()];

/** Dose, duration and schedule patterns that must never appear in the treatment tab. */
const REGIMEN =
  /\b\d+(\.\d+)?\s*(mg|mcg|g|ml|mL|units?|days?|weeks?|months?|hours?|times)\b|\b(twice|once) (a|per|daily)\b|\bevery \d/i;

describe("treatment audit (every test organism)", () => {
  for (const p of profiles) {
    it(`${p.scientificName.value}: banner first, attributed summaries only, no regimens`, () => {
      const tab = treatmentTab(backend, p);
      const first = tab.firstElementChild;
      expect(first?.getAttribute("data-testid")).toBe("treatment-banner");
      expect(first?.textContent).toContain(BANNER);
      const items = tab.querySelectorAll(".treatment-summary");
      expect(items.length).toBe(p.treatment.summaries.length);
      items.forEach((item, i) => {
        const s = p.treatment.summaries[i];
        expect(s).toBeDefined();
        expect(item.querySelector(".prov")?.textContent).toContain(s?.prov.source ?? "missing");
        expect(item.textContent).toMatch(/fetched \d{4}-\d{2}-\d{2}/);
        expect(s?.value.text).not.toMatch(/\d/);
      });
      if (items.length === 0) expect(tab.textContent).toContain("No verified summary in our sources.");
      const treatmentSection = tab.querySelector("section");
      expect(treatmentSection?.textContent ?? "").not.toMatch(REGIMEN);
    });
  }
});

describe("biology tab shows only fields for the group", () => {
  for (const p of profiles) {
    it(`${p.scientificName.value} (${p.group})`, () => {
      const headings = [...biologyTab(backend, p, () => undefined).querySelectorAll("h3")].map(
        (h) => h.textContent,
      );
      if (p.group === "bacteria") expect(headings).toContain("Gram stain");
      else expect(headings).not.toContain("Gram stain");
      if (p.group === "virus") expect(headings).toContain("Virion size");
    });
  }
});

describe("disease tab", () => {
  it("never shows a map or region list, and credits MedlinePlus on every patient page", () => {
    for (const p of profiles) {
      const tab = diseaseTab(backend, p, () => undefined);
      expect(tab.textContent).toContain("no verified geographic distribution");
      const pages = tab.querySelectorAll(".patient-info");
      pages.forEach((pg) => {
        expect(pg.textContent).toContain("Courtesy of MedlinePlus from the National Library of Medicine.");
      });
    }
  });
});

describe("compare", () => {
  it("cross-group comparison marks non-applicable fields and keeps the honesty banner", async () => {
    const c = loadComparisons().get("562-2697049");
    expect(c).toBeDefined();
    const gram = c?.rows.find((r) => r.field === "gramStain");
    expect(gram?.status).toBe("notComparable");
    expect(c?.warnings.join(" ")).toContain("Differences may reflect real biology");
    const view = new CompareView(new FixtureBackend("normal", 0), () => undefined);
    view.show(562, 2697049, []);
    await new Promise((r) => setTimeout(r, 20));
    const text = view.root.textContent;
    expect(text).toContain(STATUS_TEXT.notComparable.text);
    expect(text).toContain("Different groups");
  });

  it("every status has words, not only an icon", () => {
    for (const v of Object.values(STATUS_TEXT)) expect(v.text.length).toBeGreaterThan(3);
  });
});

describe("sources drawer grouping", () => {
  it("collapses many records per source into one entry", () => {
    const sars = profiles.find((p) => p.taxonId === 2697049);
    expect(sars).toBeDefined();
    const groups = groupBySource(sars?.sources ?? []);
    expect(groups.length).toBeLessThan(10);
    expect(groups.reduce((n, g) => n + g.records.length, 0)).toBe(sars?.sources.length);
  });
});
