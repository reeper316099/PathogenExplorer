// Coverage meter: an SVG ring with the filled/applicable count, plus a text-table fallback listing
// every field as filled, not available or not applicable. The ring is decorative (aria-hidden);
// the text and the table carry the information.
import type { Coverage, FieldStatus } from "../api/schemas";
import { el } from "./dom";

const SVG_NS = "http://www.w3.org/2000/svg";

/** svg creates an SVG element with attributes. */
function svg(tag: string, attrs: Record<string, string>): SVGElement {
  const node = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
  return node;
}

/** coverageFraction is filled/applicable as 0..1 (0 when nothing applies). */
export function coverageFraction(c: Coverage): number {
  return c.applicable === 0 ? 0 : c.filled / c.applicable;
}

/** ring draws the progress ring: circumference math, the arc length is fraction × 2πr. */
function ring(fraction: number): SVGElement {
  const r = 16;
  const circ = 2 * Math.PI * r;
  const root = svg("svg", {
    viewBox: "0 0 40 40",
    width: "44",
    height: "44",
    "aria-hidden": "true",
    class: "ring",
  });
  root.append(
    svg("circle", {
      cx: "20",
      cy: "20",
      r: String(r),
      class: "ring-track",
      fill: "none",
      "stroke-width": "5",
    }),
    svg("circle", {
      cx: "20",
      cy: "20",
      r: String(r),
      class: "ring-fill",
      fill: "none",
      "stroke-width": "5",
      "stroke-dasharray": `${(fraction * circ).toFixed(2)} ${circ.toFixed(2)}`,
      transform: "rotate(-90 20 20)",
    }),
  );
  return root;
}

/** statusText words a field status. */
function statusText(f: FieldStatus): string {
  switch (f.status) {
    case "filled":
      return f.atOtherRank ? "Filled (known only at a higher rank)" : "Filled";
    case "notAvailable":
      return "Not available";
    case "notApplicable":
      return "Not applicable to this group";
  }
}

/** coverageTable is the accessible breakdown of every field. */
export function coverageTable(c: Coverage): HTMLElement {
  return el(
    "table",
    { class: "coverage-table" },
    el("caption", {}, "Which fields our sources could fill for this organism"),
    el(
      "thead",
      {},
      el(
        "tr",
        {},
        el("th", { scope: "col" }, "Field"),
        el("th", { scope: "col" }, "Tab"),
        el("th", { scope: "col" }, "Status"),
      ),
    ),
    el(
      "tbody",
      {},
      ...c.perField.map((f) =>
        el(
          "tr",
          { class: `cov-${f.status}` },
          el("td", {}, f.label),
          el("td", {}, f.tab),
          el("td", {}, statusText(f)),
        ),
      ),
    ),
  );
}

/** coverageMeter renders the ring, the "12 of 19 fields" text, and a disclosure with the table. */
export function coverageMeter(c: Coverage): HTMLElement {
  const text = `${String(c.filled)} of ${String(c.applicable)} fields filled`;
  return el(
    "details",
    { class: "coverage" },
    el(
      "summary",
      { "aria-label": `Coverage: ${text}. Show which fields.` },
      ring(coverageFraction(c)),
      el("span", { class: "coverage-text" }, text),
    ),
    el(
      "div",
      { class: "coverage-popover" },
      el(
        "p",
        { class: "muted" },
        "“Not available” means our sources have no verified value — not that the fact does not exist.",
      ),
      coverageTable(c),
    ),
  );
}
