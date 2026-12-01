// Verifies the design tokens instead of trusting them:
//  1. The five group colors stay distinguishable under simulated protanopia, deuteranopia and
//     tritanopia. Simulation: Machado, Oliveira & Fernandes (2009) matrices at severity 1.0,
//     applied in linear RGB; distance: CIE76 ΔE in CIELAB (D65). ΔE ≥ 10 is used as "clearly
//     different". Color is never the only signal anyway (every badge has a text label).
//  2. Text/background pairs meet WCAG 2.x contrast ≥ 4.5:1 in both themes.
import { describe, expect, it } from "vitest";
import tokens from "../src/styles/tokens.css?raw";

type RGB = [number, number, number];

/** readVar finds `--name: #hex;` inside a CSS block. */
function readVar(block: string, name: string): string {
  const m = new RegExp(`--${name}:\\s*(#[0-9a-fA-F]{6})`).exec(block);
  if (!m?.[1]) throw new Error(`token --${name} not found`);
  return m[1];
}

/** blocks returns the light (:root) and dark ([data-theme="dark"]) token blocks. */
function blocks(): { light: string; dark: string } {
  const dark = /\[data-theme="dark"\]\s*\{([^}]*)\}/.exec(tokens)?.[1] ?? "";
  const light = /:root\s*\{([^}]*)\}/.exec(tokens)?.[1] ?? "";
  return { light, dark };
}

/** hex parses #rrggbb to 0..1 sRGB. */
function hex(h: string): RGB {
  const n = parseInt(h.slice(1), 16);
  return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255];
}

/** toLinear converts sRGB to linear light. */
function toLinear(c: number): number {
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

/** luminance is WCAG relative luminance. */
function luminance(rgb: RGB): number {
  const [r, g, b] = rgb.map(toLinear) as RGB;
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** contrast is the WCAG contrast ratio. */
function contrast(a: string, b: string): number {
  const [la, lb] = [luminance(hex(a)), luminance(hex(b))];
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

/** Machado 2009 simulation matrices, severity 1.0 (linear RGB). */
const MACHADO: Record<string, number[][]> = {
  protanopia: [
    [0.152286, 1.052583, -0.204868],
    [0.114503, 0.786281, 0.099216],
    [-0.003882, -0.048116, 1.051998],
  ],
  deuteranopia: [
    [0.367322, 0.860646, -0.227968],
    [0.280085, 0.672501, 0.047413],
    [-0.01182, 0.04294, 0.968881],
  ],
  tritanopia: [
    [1.255528, -0.076749, -0.178779],
    [-0.078411, 0.930809, 0.147602],
    [0.004733, 0.691367, 0.3039],
  ],
};

/** simulate applies a deficiency matrix to a color (returns linear RGB, clamped). */
function simulate(c: string, kind: string): RGB {
  const lin = hex(c).map(toLinear) as RGB;
  const m = MACHADO[kind] ?? MACHADO["protanopia"] ?? [];
  return [0, 1, 2].map((i) => {
    const row = m[i] ?? [0, 0, 0];
    return Math.min(1, Math.max(0, (row[0] ?? 0) * lin[0] + (row[1] ?? 0) * lin[1] + (row[2] ?? 0) * lin[2]));
  }) as RGB;
}

/** lab converts linear RGB to CIELAB (D65). */
function lab(lin: RGB): RGB {
  const [r, g, b] = lin;
  const x = (0.4124 * r + 0.3576 * g + 0.1805 * b) / 0.95047;
  const y = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  const z = (0.0193 * r + 0.1192 * g + 0.9505 * b) / 1.08883;
  const f = (t: number): number => (t > 0.008856 ? Math.cbrt(t) : 7.787 * t + 16 / 116);
  return [116 * f(y) - 16, 500 * (f(x) - f(y)), 200 * (f(y) - f(z))];
}

/** deltaE is CIE76 distance. */
function deltaE(a: RGB, b: RGB): number {
  return Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2]);
}

const GROUPS = ["bacteria", "virus", "fungus", "protozoan", "helminth"];

describe("group palette (colorblind safety)", () => {
  it("every pair stays ≥ 10 ΔE apart under normal vision and three simulated deficiencies", () => {
    const { light } = blocks();
    const colors = GROUPS.map((g) => readVar(light, `group-${g}`));
    const report: string[] = [];
    for (const kind of ["normal", "protanopia", "deuteranopia", "tritanopia"]) {
      let worst = Infinity;
      let pair = "";
      for (let i = 0; i < colors.length; i++) {
        for (let j = i + 1; j < colors.length; j++) {
          const ci = colors[i] ?? "#000000";
          const cj = colors[j] ?? "#000000";
          const a = kind === "normal" ? lab(hex(ci).map(toLinear) as RGB) : lab(simulate(ci, kind));
          const b = kind === "normal" ? lab(hex(cj).map(toLinear) as RGB) : lab(simulate(cj, kind));
          const d = deltaE(a, b);
          if (d < worst) {
            worst = d;
            pair = `${GROUPS[i] ?? ""}/${GROUPS[j] ?? ""}`;
          }
        }
      }
      report.push(`${kind}: min ΔE ${worst.toFixed(1)} (${pair})`);
      expect(worst, report.join("; ")).toBeGreaterThanOrEqual(10);
    }
    console.info(report.join("\n"));
  });
});

describe("contrast (WCAG ≥ 4.5:1)", () => {
  it("text colors on every surface, both themes, plus links and buttons", () => {
    const failures: string[] = [];
    for (const [theme, block] of Object.entries(blocks())) {
      const v = (n: string): string => readVar(block, n);
      const pairs: [string, string, string][] = [
        ["text/bg", v("text"), v("bg")],
        ["text/surface", v("text"), v("surface")],
        ["text/surface-2", v("text"), v("surface-2")],
        ["muted/bg", v("text-muted"), v("bg")],
        ["muted/surface", v("text-muted"), v("surface")],
        ["muted/surface-2", v("text-muted"), v("surface-2")],
        ["link/surface", v("primary"), v("surface")],
        ["link/surface-2", v("primary"), v("surface-2")],
        ["button", v("on-primary"), v("primary")],
        ["danger/surface", v("danger"), v("surface")],
        ["danger/surface-2", v("danger"), v("surface-2")],
      ];
      for (const [name, fg, bg] of pairs) {
        const c = contrast(fg, bg);
        if (c < 4.5) failures.push(`${theme} ${name}: ${c.toFixed(2)}`);
      }
    }
    const { light } = blocks();
    for (const stop of ["header-from", "header-to"]) {
      const c = contrast("#ffffff", readVar(light, stop));
      if (c < 4.5) failures.push(`header white on ${stop}: ${c.toFixed(2)}`);
    }
    expect(failures).toEqual([]);
  });
});
