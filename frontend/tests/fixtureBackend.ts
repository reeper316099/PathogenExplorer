// Test double for the Go backend, used by unit tests and by Playwright through test.html.
// It serves profiles and search results that Go built from the recorded API fixtures
// (tools/uidata), validating every one with the production zod schemas. Scenarios can simulate
// offline mode, rate limiting and a failing genome section. Never part of the production build.
import { fail, ok, type Backend, type Cancellable, type Result } from "../src/api/backend";
import {
  BrowseSchema,
  ComparisonSchema,
  TreeNodeSchema,
  type Browse,
  type TreeNode,
  ProfileSchema,
  type Comparison,
  SearchResultSchema,
  type CurrentData,
  type Dashboard,
  type Library,
  type LibraryOp,
  type LiveResult,
  type MenuCommand,
  type NetRetryEvent,
  type NetStatus,
  type Profile,
  type RefreshResult,
  type SearchResult,
  type Theme,
} from "../src/api/schemas";
import { FixtureLibrary } from "./fixtureLibrary";
import profilesJSON from "./data/profiles.json";
import browseJSON from "./data/browse.json";
import comparisonsJSON from "./data/comparisons.json";
import treeJSON from "./data/tree.json";
import searchesJSON from "./data/searches.json";

/** Scenario switches behavior for UI tests. */
export type Scenario = "normal" | "offline" | "ratelimited" | "genome-error" | "slow";

const BUILT_IN_AT = "2026-12-03T00:00:00Z";
const SOURCE_CARDS = [
  { key: "ncbiTaxonomy", label: "NCBI taxonomy: names and lineage", host: "api.ncbi.nlm.nih.gov", needs: "" },
  { key: "ncbiGenome", label: "NCBI genome assemblies", host: "api.ncbi.nlm.nih.gov", needs: "" },
  {
    key: "wikidata",
    label: "Wikidata: diseases, hosts, spread, vaccines",
    host: "query.wikidata.org",
    needs: "",
  },
  { key: "wikipedia", label: "Wikipedia summary", host: "en.wikipedia.org", needs: "Asks Wikidata first." },
  {
    key: "medlineplus",
    label: "MedlinePlus patient pages and treatment",
    host: "connect.medlineplus.gov",
    needs: "",
  },
  { key: "bacdive", label: "BacDive: Gram stain, shape, motility", host: "api.bacdive.dsmz.de", needs: "" },
];

/** loadProfiles validates every exported profile with the production schema. */
export function loadProfiles(): Map<number, Profile> {
  const out = new Map<number, Profile>();
  for (const [id, raw] of Object.entries(profilesJSON as Record<string, unknown>)) {
    out.set(Number(id), ProfileSchema.parse(raw));
  }
  return out;
}

/** loadSearches validates every exported search result. */
export function loadSearches(): Map<string, SearchResult> {
  const out = new Map<string, SearchResult>();
  for (const [q, raw] of Object.entries(searchesJSON as Record<string, unknown>))
    out.set(q, SearchResultSchema.parse(raw));
  return out;
}

/** loadComparisons validates every exported comparison (keys are "a-b"). */
export function loadComparisons(): Map<string, Comparison> {
  const out = new Map<string, Comparison>();
  for (const [k, raw] of Object.entries(comparisonsJSON as Record<string, unknown>))
    out.set(k, ComparisonSchema.parse(raw));
  return out;
}

/** FixtureBackend implements Backend over the exported data. */
export class FixtureBackend implements Backend {
  theme: Theme = "light";
  opened: string[] = [];
  private readonly profiles = loadProfiles();
  private readonly searches = loadSearches();
  private readonly comparisons = loadComparisons();
  exported: string[] = [];
  printed = 0;
  private readonly viewed = new Set<number>();
  /** Saved organisms and folders (same rules as Go's library). */
  readonly library = new FixtureLibrary();
  /** Profiles treated as built in (empty = everything is "live", as before). */
  readonly builtIn = new Set<number>();
  /** Source checks that were asked for, and their remembered results. */
  readonly checked: string[] = [];
  private readonly checks = new Map<string, LiveResult>();
  /** now is the clock used for "saved" times; tests may replace it. */
  now = (): Date => new Date();
  private failedOnce = new Set<string>();
  private menu: ((c: MenuCommand) => void)[] = [];
  private retry: ((e: NetRetryEvent) => void)[] = [];

  /** constructor takes the scenario and an artificial latency in ms. */
  constructor(
    private scenario: Scenario = "normal",
    private readonly latencyMs = 120,
  ) {}

  /** delayed resolves after the configured latency, unless canceled. */
  private delayed<T>(produce: () => Result<T>): Cancellable<T> {
    let timer = 0;
    let settle: (r: Result<T>) => void = () => undefined;
    const result = new Promise<Result<T>>((resolve) => {
      settle = resolve;
      const ms = this.scenario === "slow" ? 2500 : this.latencyMs;
      timer = window.setTimeout(() => {
        resolve(produce());
      }, ms);
    });
    return {
      result,
      cancel: () => {
        window.clearTimeout(timer);
        settle(fail("canceled", "Request canceled."));
      },
    };
  }

  search(query: string, group: string): Cancellable<SearchResult> {
    return this.delayed(() => {
      if (this.scenario === "offline")
        return fail("network_down", "You appear to be offline and this isn't in the cache yet.");
      const known = this.searches.get(query);
      const base: SearchResult = known ?? this.localSearch(query);
      if (group === "") return ok(base);
      const candidates = base.candidates.filter((c) => c.group === group);
      return ok({
        ...base,
        candidates,
        kind: candidates.length === 0 ? "none" : base.kind,
        message: candidates.length === 0 ? `No ${group} matches “${query}”.` : base.message,
      });
    });
  }

  /** localSearch is a simple prefix filter used for queries that were not exported. */
  private localSearch(query: string): SearchResult {
    const q = query.trim().toLowerCase();
    const candidates = [...this.profiles.values()]
      .filter((p) => q !== "" && p.scientificName.value.toLowerCase().startsWith(q))
      .map((p) => ({
        taxonId: p.taxonId,
        name: p.scientificName.value,
        rank: p.rank,
        group: p.group,
        lists: p.pathogenLists.length,
        origin: "curatedList" as const,
        exact: p.scientificName.value.toLowerCase() === q,
        why: "Prefix match (test data)",
        note: "",
      }));
    return {
      query,
      kind:
        candidates.length === 0
          ? "none"
          : candidates.length === 1 && candidates[0]?.exact
            ? "unique"
            : "ambiguous",
      candidates,
      message: candidates.length === 0 ? `No organism found for “${query}”.` : "",
    };
  }

  getProfile(taxonId: number): Cancellable<Profile> {
    return this.delayed(() => {
      if (taxonId === 3)
        return fail(
          "no_record",
          "NCBI Taxonomy has no current record for this ID. It may have been deleted, or it was never assigned.",
        );
      const p = this.profiles.get(taxonId);
      if (!p) return fail("not_found", "Not in the test data.");
      if (this.scenario === "offline" && !this.viewed.has(p.taxonId))
        return fail("network_down", "You appear to be offline and this isn't in the cache yet.");
      if (this.scenario === "ratelimited" && !this.failedOnce.has(`rl-${String(taxonId)}`)) {
        this.failedOnce.add(`rl-${String(taxonId)}`);
        for (const h of this.retry) h({ host: "api.ncbi.nlm.nih.gov", reason: "rate_limited", waitMs: 4000 });
        return fail("rate_limited", "A data source asked us to slow down. Try again shortly.", 4);
      }
      this.viewed.add(p.taxonId);
      this.remember(p);
      if (this.builtIn.has(p.taxonId)) return ok({ ...p, builtIn: { gatheredAt: BUILT_IN_AT } });
      if (this.scenario === "genome-error" && !this.failedOnce.has(`g-${String(taxonId)}`)) {
        this.failedOnce.add(`g-${String(taxonId)}`);
        return ok({
          ...p,
          genome: { ...p.genome, assemblies: [], levelCounts: [], shown: 0, total: 0 },
          errors: [{ section: "genome", kind: "timeout", message: "A data source took too long to answer." }],
        });
      }
      return ok(p);
    });
  }

  /** remember mimics Go's AddViewed. */
  private remember(p: Profile): void {
    this.library.save(p, this.now());
  }

  /** seedSaved opens these organisms (without latency) so a test starts with a filled dashboard. */
  seedSaved(ids: number[]): void {
    for (const id of [...ids].reverse()) {
      const p = this.profiles.get(id);
      if (p) {
        this.viewed.add(p.taxonId);
        this.remember(p);
      }
    }
  }

  compare(a: number, b: number): Cancellable<Comparison> {
    return this.delayed(() => {
      const c = this.comparisons.get(`${String(a)}-${String(b)}`);
      return c ? ok(c) : fail("not_found", "This pair is not in the test data.");
    });
  }

  exportComparisonCSV(a: number, b: number): Promise<Result<string>> {
    const path = `/tmp/comparison-${String(a)}-${String(b)}.csv`;
    this.exported.push(path);
    return Promise.resolve(ok(path));
  }

  browse(): Promise<Result<Browse>> {
    return Promise.resolve(ok(BrowseSchema.parse(browseJSON)));
  }

  getTree(): Promise<Result<TreeNode>> {
    return Promise.resolve(ok(TreeNodeSchema.parse(treeJSON)));
  }

  getCitation(taxonId: number): Promise<Result<string>> {
    const p = this.profiles.get(taxonId);
    if (!p) return Promise.resolve(fail("not_found", "Not in the test data."));
    const sources = [...new Set(p.sources.map((s) => `${s.source} (${s.license})`))].join("; ");
    return Promise.resolve(
      ok(
        `${p.scientificName.value} (NCBI Taxonomy ID ${String(p.taxonId)}). PathogenExplorer test profile. Sources: ${sources}.`,
      ),
    );
  }

  exportProfileJSON(taxonId: number): Promise<Result<string>> {
    const path = `/tmp/profile-${String(taxonId)}.json`;
    this.exported.push(path);
    return Promise.resolve(ok(path));
  }

  printProfile(): Promise<Result<null>> {
    this.printed++;
    return Promise.resolve(ok(null));
  }

  getLibrary(): Promise<Result<Library>> {
    const items = this.library.items;
    return Promise.resolve(
      ok({ version: 1 as const, recents: items.slice(0, 20), favorites: items.filter((i) => i.favorite) }),
    );
  }

  toggleFavorite(taxonId: number): Promise<Result<boolean>> {
    const it = this.library.items.find((x) => x.taxonId === taxonId);
    if (!it) return Promise.resolve(fail("invalid_argument", "not viewed"));
    it.favorite = !it.favorite;
    return Promise.resolve(ok(it.favorite));
  }

  getDashboard(): Promise<Result<Dashboard>> {
    const d = this.library.dashboard();
    for (const it of d.items)
      if (this.builtIn.has(it.taxonId))
        Object.assign(it, { builtIn: true, bytes: 0, entries: 0, outOfDate: false, dataFrom: BUILT_IN_AT });
    return Promise.resolve(ok(d));
  }

  getCurrentData(taxonId: number): Promise<Result<CurrentData>> {
    if (!this.builtIn.has(taxonId)) return Promise.resolve(ok({ builtIn: false, gatheredAt: "", cards: [] }));
    const bacterium = this.profiles.get(taxonId)?.group === "bacteria";
    const cards = SOURCE_CARDS.map((source) => {
      const applicable = source.key !== "bacdive" || bacterium;
      return {
        source,
        applicable,
        reason: applicable ? "" : "BacDive only covers bacterial species.",
        last: this.checks.get(`${String(taxonId)}:${source.key}`),
      };
    });
    return Promise.resolve(ok({ builtIn: true, gatheredAt: BUILT_IN_AT, cards }));
  }

  checkSource(taxonId: number, source: string): Cancellable<LiveResult> {
    return this.delayed(() => {
      this.checked.push(source);
      const base = {
        source,
        checkedAt: this.now()
          .toISOString()
          .replace(/\.\d+Z$/, "Z"),
        message: "",
        fields: [],
      };
      let r: LiveResult;
      if (this.scenario === "offline")
        r = { ...base, status: "failed", message: "Could not reach the source. Are you offline?" };
      else if (source === "wikidata")
        r = {
          ...base,
          status: "differs",
          fields: [
            {
              label: "Hosts",
              builtIn: ["Homo sapiens"],
              live: ["Homo sapiens", "Bos taurus"],
              differs: true,
            },
            { label: "Diseases", builtIn: ["malaria"], live: ["malaria"], differs: false },
          ],
        };
      else
        r = {
          ...base,
          status: "same",
          fields: [{ label: "Rank", builtIn: ["species"], live: ["species"], differs: false }],
        };
      this.checks.set(`${String(taxonId)}:${source}`, r);
      return ok(r);
    });
  }

  editLibrary(op: LibraryOp): Promise<Result<Dashboard>> {
    const r = this.library.apply(op);
    if (!r.ok) return Promise.resolve(r);
    for (const id of r.value) this.viewed.delete(id);
    return Promise.resolve(ok(this.library.dashboard()));
  }

  refreshOrganism(taxonId: number): Cancellable<RefreshResult> {
    return this.delayed(() => {
      const it = this.library.items.find((x) => x.taxonId === taxonId);
      if (!it) return fail("invalid_argument", "That organism is not saved.");
      if (this.scenario === "offline") return ok({ item: { ...it }, refreshed: 0, kept: it.entries });
      it.outOfDate = false;
      it.dataFrom = this.now()
        .toISOString()
        .replace(/\.\d+Z$/, "Z");
      return ok({ item: { ...it }, refreshed: it.entries, kept: 0 });
    });
  }

  appInfo(): ReturnType<Backend["appInfo"]> {
    return Promise.resolve(
      ok({
        name: "PathogenExplorer",
        version: "test",
        goVersion: "go (test double)",
        platform: "browser/test",
        seedCount: 145,
        seedBuiltAt: "2026-12-01",
        builtInCount: this.builtIn.size,
        builtInAt: this.builtIn.size ? BUILT_IN_AT : "",
        apiHosts: [
          "api.ncbi.nlm.nih.gov",
          "query.wikidata.org",
          "en.wikipedia.org",
          "connect.medlineplus.gov",
          "api.bacdive.dsmz.de",
        ],
      }),
    );
  }

  netStatus(): Promise<Result<NetStatus>> {
    const offline = this.scenario === "offline";
    return Promise.resolve(
      ok({
        offline,
        forcedOffline: false,
        cache: {
          entries: this.library.items.reduce((n, i) => n + i.entries, 0),
          bytes: this.library.dashboard().cacheBytes,
          maxBytes: 200 * 1024 * 1024,
          hits: 0,
          staleHits: 0,
          misses: 0,
          evictions: 0,
          corrupt: 0,
          touchErrors: 0,
        },
      }),
    );
  }

  setOfflineMode(on: boolean): Promise<Result<null>> {
    this.scenario = on ? "offline" : "normal";
    return Promise.resolve(ok(null));
  }

  clearCache(): Promise<Result<null>> {
    this.viewed.clear();
    return Promise.resolve(ok(null));
  }

  openExternal(url: string): Promise<Result<null>> {
    this.opened.push(url);
    return Promise.resolve(ok(null));
  }

  getSettings(): ReturnType<Backend["getSettings"]> {
    return Promise.resolve(ok({ theme: this.theme }));
  }

  setTheme(t: Theme): Promise<Result<null>> {
    this.theme = t;
    return Promise.resolve(ok(null));
  }

  onNetRetry(h: (e: NetRetryEvent) => void): () => void {
    this.retry.push(h);
    return () => {
      this.retry = this.retry.filter((x) => x !== h);
    };
  }

  onMenuCommand(h: (c: MenuCommand) => void): () => void {
    this.menu.push(h);
    return () => {
      this.menu = this.menu.filter((x) => x !== h);
    };
  }

  /** emitMenu simulates Go sending a menu command. */
  emitMenu(c: MenuCommand): void {
    for (const h of this.menu) h(c);
  }
}
