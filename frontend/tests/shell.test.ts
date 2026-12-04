import { describe, expect, it, vi } from "vitest";
import fc from "fast-check";
import { AppInfoSchema, MenuCommandSchema, NetStatusSchema } from "../src/api/schemas";
import { toError } from "../src/api/errors";
import { formatRoute, parseRoute, type Route } from "../src/router";
import { coverageFraction } from "../src/ui/coverageMeter";
import { formatBytes } from "../src/ui/dom";
import { formatBp, isItalicName, relativeAge } from "../src/ui/format";
import { renderResult } from "../src/ui/searchView";
import { Shell } from "../src/ui/shell";
import { describeRetry, describeStatus } from "../src/ui/statusBar";
import { nextTheme, resolveTheme } from "../src/ui/theme";
import { FixtureBackend, loadProfiles, loadSearches } from "./fixtureBackend";

describe("Go ↔ frontend contract", () => {
  it("every profile Go built from the recorded fixtures validates against the zod schema", () => {
    const profiles = loadProfiles();
    expect(profiles.size).toBe(19);
    for (const p of profiles.values()) {
      expect(p.treatment.bannerRequired).toBe(true);
      for (const s of p.sources) expect(s.source.length).toBeGreaterThan(0);
    }
  });
  it("every exported search result validates", () => {
    expect(loadSearches().size).toBeGreaterThan(5);
  });
  it("normalizes a null host list from Go to []", () => {
    const r = AppInfoSchema.parse({
      name: "P",
      version: "1",
      goVersion: "g",
      platform: "p",
      apiHosts: null,
      seedCount: 1,
      seedBuiltAt: "x",
      builtInCount: 0,
      builtInAt: "",
    });
    expect(r.apiHosts).toEqual([]);
  });
  it("rejects malformed status and unknown menu commands", () => {
    expect(NetStatusSchema.safeParse({ offline: "no" }).success).toBe(false);
    expect(MenuCommandSchema.safeParse("rm -rf").success).toBe(false);
  });
  it("reads Go's typed APIError from a rejected call's cause", () => {
    const r = toError({
      message: "x",
      cause: { kind: "rate_limited", message: "slow down", retryAfterSec: 4 },
    });
    expect(r).toEqual({ ok: false, error: { kind: "rate_limited", message: "slow down", retryAfterSec: 4 } });
    const s = toError({
      message: "x",
      cause: JSON.stringify({ kind: "network_down", message: "offline", retryAfterSec: 0 }),
    });
    expect(s.ok ? "" : s.error.kind).toBe("network_down");
    const u = toError(new Error("boom"));
    expect(u.ok ? "" : u.error.kind).toBe("internal");
  });
});

describe("router", () => {
  it("round-trips every route", () => {
    const routes: Route[] = [
      { name: "home", folder: "" },
      { name: "home", folder: "f12" },
      { name: "about" },
      { name: "taxon", id: 562, tab: "genome" },
      { name: "search", q: "baker's yeast & co", group: "fungus" },
    ];
    for (const r of routes) expect(parseRoute(formatRoute(r))).toEqual(r);
  });
  it("rejects bad IDs, tabs and groups", () => {
    expect(parseRoute("#/taxon/-5")).toEqual({ name: "home", folder: "" });
    expect(parseRoute("#/folder/../x")).toEqual({ name: "home", folder: "" });
    expect(parseRoute("#/taxon/562/drop")).toEqual({ name: "taxon", id: 562, tab: "overview" });
    expect(parseRoute("#/search?q=x&group=plants")).toEqual({ name: "search", q: "x", group: "" });
  });
  it("search queries survive encoding (property)", () => {
    fc.assert(
      fc.property(fc.string(), (q) => {
        expect(parseRoute(formatRoute({ name: "search", q, group: "" }))).toEqual({
          name: "search",
          q,
          group: "",
        });
      }),
    );
  });
});

describe("formatting", () => {
  it("italicizes by naming convention", () => {
    expect(isItalicName("species", "bacteria")).toBe(true);
    expect(isItalicName("order", "bacteria")).toBe(false);
    expect(isItalicName("no rank", "virus")).toBe(false); // "Influenza A virus"
    expect(isItalicName("genus", "virus")).toBe(true); // Norovirus
  });
  it("formats genome sizes and ages", () => {
    expect(formatBp(4641652)).toBe("4,641,652 bp (4.64 Mb)");
    expect(formatBp(29903)).toBe("29,903 bp (29.9 kb)");
    expect(relativeAge("2026-11-28T00:00:00Z", new Date("2026-12-01T00:00:00Z"))).toBe("3 days ago");
    expect(relativeAge("garbage")).toBe("at an unknown time");
  });
  it("coverage fraction stays within 0..1", () => {
    expect(coverageFraction({ filled: 0, applicable: 0, perField: [] })).toBe(0);
    expect(coverageFraction({ filled: 12, applicable: 19, perField: [] })).toBeCloseTo(0.6316, 3);
  });
  it("formatBytes always yields a unit (property)", () => {
    fc.assert(
      fc.property(fc.nat(10_000_000), (n) => {
        expect(formatBytes(n)).toMatch(/^\d+(\.\d)? (B|KB|MB|GB)$/);
      }),
    );
  });
  it("status and retry text", () => {
    const b = {
      offline: false,
      forcedOffline: false,
      cache: {
        entries: 1,
        bytes: 1,
        maxBytes: 2,
        hits: 0,
        staleHits: 0,
        misses: 0,
        evictions: 0,
        corrupt: 0,
        touchErrors: 0,
      },
    };
    expect(describeStatus({ ...b, offline: true }).network).toMatch(/Offline/);
    expect(describeRetry({ host: "api.ncbi.nlm.nih.gov", reason: "rate_limited", waitMs: 3200 })).toBe(
      "Rate limited by api.ncbi.nlm.nih.gov — retrying in 4 s",
    );
    expect(resolveTheme("system", true)).toBe("dark");
    expect(nextTheme("dark")).toBe("light");
  });
});

describe("search rendering", () => {
  it("groups yeast candidates and explains the order, never auto-picking", () => {
    const yeast = loadSearches().get("yeast");
    if (!yeast) throw new Error("missing fixture search");
    const node = renderResult(yeast);
    expect(node.querySelector(".disambiguation")?.textContent).toMatch(/pick the one you mean/);
    expect(node.querySelectorAll("button.result").length).toBe(yeast.candidates.length);
    expect(node.querySelectorAll("details.why").length).toBe(yeast.candidates.length);
  });
});

describe("shell", () => {
  it("loads a profile from the test double and renders header, tabs and provenance", async () => {
    vi.useFakeTimers({ toFake: ["setInterval"] });
    location.hash = "#/taxon/562/overview";
    const root = document.createElement("div");
    document.body.append(root);
    const backend = new FixtureBackend("normal", 0);
    await new Shell(root, backend).start();
    await vi.waitFor(() => {
      expect(root.querySelector(".profile-header h1")?.textContent).toContain("Escherichia coli");
    });
    expect(root.querySelector(".profile-header em.sci-name")).not.toBeNull();
    expect(root.querySelector('[role="tab"][aria-selected="true"]')?.textContent).toBe("Overview");
    expect(root.querySelectorAll(".prov").length).toBeGreaterThan(3);
    expect(root.querySelector(".coverage-text")?.textContent).toMatch(/of \d+ fields filled/);
    // The rendered page never contains markup from data: all text nodes, no injected elements.
    expect(new XMLSerializer().serializeToString(root)).not.toMatch(/<script|<a href=/);
    root.remove();
    vi.useRealTimers();
  });

  it("never uses innerHTML for data (source check)", async () => {
    const files = import.meta.glob("../src/**/*.ts", { query: "?raw", import: "default" });
    for (const load of Object.values(files)) {
      const src = await load();
      expect(src).not.toMatch(/\.innerHTML\s*=|insertAdjacentHTML|outerHTML\s*=/);
    }
  });
});
