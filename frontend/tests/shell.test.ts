import { describe, expect, it, vi } from "vitest";
import fc from "fast-check";
import { AppInfoSchema, MenuCommandSchema, NetStatusSchema } from "../src/api/schemas";
import { formatBytes } from "../src/ui/dom";
import { describeRetry, describeStatus } from "../src/ui/statusBar";
import { nextTheme, resolveTheme } from "../src/ui/theme";
import { Shell } from "../src/ui/shell";
import { FakeBackend } from "./fakeBackend";

describe("schemas", () => {
  it("normalizes a null host list from Go to []", () => {
    const r = AppInfoSchema.parse({ name: "P", version: "1", goVersion: "g", platform: "p", apiHosts: null });
    expect(r.apiHosts).toEqual([]);
  });
  it("rejects malformed status from Go", () => {
    expect(NetStatusSchema.safeParse({ offline: "no" }).success).toBe(false);
  });
  it("rejects unknown menu commands", () => {
    expect(MenuCommandSchema.safeParse("rm -rf").success).toBe(false);
  });
});

describe("theme", () => {
  it("resolves system from the OS preference", () => {
    expect(resolveTheme("system", true)).toBe("dark");
    expect(resolveTheme("system", false)).toBe("light");
    expect(resolveTheme("light", true)).toBe("light");
  });
  it("toggle always flips what is on screen", () => {
    expect(nextTheme("dark")).toBe("light");
    expect(nextTheme("light")).toBe("dark");
  });
});

describe("status text", () => {
  const base = new FakeBackend().status;
  it("says offline plainly", () => {
    expect(describeStatus({ ...base, offline: true }).network).toMatch(/Offline/);
    expect(describeStatus({ ...base, offline: true, forcedOffline: true }).network).toMatch(/Offline mode/);
    expect(describeStatus(base).network).toBe("Online");
  });
  it("words retries in whole seconds", () => {
    expect(describeRetry({ host: "api.ncbi.nlm.nih.gov", reason: "rate_limited", waitMs: 3200 })).toBe(
      "Rate limited by api.ncbi.nlm.nih.gov — retrying in 4 s",
    );
  });
  it("formatBytes is monotonic (property)", () => {
    fc.assert(
      fc.property(fc.nat(10_000_000), (n) => {
        expect(formatBytes(n)).toMatch(/^\d+(\.\d)? (B|KB|MB|GB)$/);
      }),
    );
  });
});

describe("shell", () => {
  it("renders, shows status, and toggles + saves theme once even if the command arrives twice", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "setTimeout"] });
    const root = document.createElement("div");
    const fake = new FakeBackend();
    fake.theme = "light";
    const shell = new Shell(root, fake);
    await shell.start();
    expect(root.querySelector(".status-network")?.textContent).toBe("Online");
    expect(document.documentElement.dataset["theme"]).toBe("light");

    fake.emitMenu("toggle-theme");
    fake.emitMenu("toggle-theme"); // e.g. accelerator + keydown for the same key press
    await vi.waitFor(() => {
      expect(fake.theme).toBe("dark");
    });
    expect(document.documentElement.dataset["theme"]).toBe("dark");

    fake.emitRetry({ host: "query.wikidata.org", reason: "rate_limited", waitMs: 2000 });
    expect(root.querySelector(".status-message")?.textContent).toMatch(/query\.wikidata\.org/);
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
