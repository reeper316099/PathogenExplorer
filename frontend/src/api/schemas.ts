// zod schemas for every value that crosses from Go into the frontend. The Go structs are the
// source of truth (Wails generates matching TS interfaces from them); these schemas re-check the
// data at runtime, so a mismatch shows up as a clear error instead of a broken screen.
// Go sends empty slices as null; `list()` turns null into [] so UI code never handles null lists.
import { z } from "zod";

/** list accepts an array or null (Go's empty slice) and always yields an array. */
function list<T extends z.ZodType>(
  item: T,
): z.ZodPipe<z.ZodNullable<z.ZodArray<T>>, z.ZodTransform<z.output<T>[], z.output<T>[] | null>> {
  return z
    .array(item)
    .nullable()
    .transform((v) => v ?? []);
}

/** Taxon IDs are positive integers. */
export const TaxonIdSchema = z.number().int().positive();

/** The six organism groups. */
export const GroupSchema = z.enum(["bacteria", "virus", "fungus", "protozoan", "helminth", "other"]);
export type Group = z.infer<typeof GroupSchema>;

/** curated / crowdsourced / derived, shown as a badge next to every value. */
export const SourceKindSchema = z.enum(["curated", "crowdsourced", "derived"]);
export type SourceKind = z.infer<typeof SourceKindSchema>;

export const RankLevelSchema = z.object({ taxonId: TaxonIdSchema, name: z.string(), rank: z.string() });
export type RankLevel = z.infer<typeof RankLevelSchema>;

/** Where one value came from. */
export const ProvenanceSchema = z.object({
  source: z.string().min(1),
  recordId: z.string(),
  url: z.string(),
  fetchedAt: z.string(),
  kind: SourceKindSchema,
  license: z.string(),
  fromCache: z.boolean(),
  stale: z.boolean(),
  note: z.string().optional(),
  atRank: RankLevelSchema.optional(),
});
export type Provenance = z.infer<typeof ProvenanceSchema>;

/** sourced wraps a value schema with provenance (mirrors Go's Sourced[T]). */
export function sourced<T extends z.ZodType>(
  value: T,
): z.ZodObject<{ value: T; prov: typeof ProvenanceSchema }> {
  return z.object({ value, prov: ProvenanceSchema });
}
export type Sourced<T> = { value: T; prov: Provenance };

const SourcedString = sourced(z.string());

export const SynonymSchema = z.object({ name: z.string(), authority: z.string(), kind: z.string() });
export type Synonym = z.infer<typeof SynonymSchema>;

export const LineageNodeSchema = z.object({ rank: z.string(), name: z.string(), taxonId: TaxonIdSchema });
export type LineageNode = z.infer<typeof LineageNodeSchema>;

export const ListMembershipSchema = z.object({
  listId: z.string(),
  title: z.string(),
  version: z.string(),
  tier: z.string(),
  listedAs: z.string(),
  citation: z.string(),
  url: z.string(),
  via: RankLevelSchema.optional(),
});
export type ListMembership = z.infer<typeof ListMembershipSchema>;

export const AssemblySchema = z.object({
  accession: z.string(),
  organismName: z.string(),
  level: z.string(),
  category: z.string(),
  sizeBp: z.number().int().positive(),
  gcPercent: z.number().nullable(),
  gcReported: z.number().nullable(),
  sequences: z.number().int(),
  organelles: z.number().int().nonnegative(),
});
export type Assembly = z.infer<typeof AssemblySchema>;

export const LevelCountSchema = z.object({ level: z.string(), count: z.number().int().nonnegative() });

export const GenomeSchema = z.object({
  basis: z.string(),
  assemblies: list(sourced(AssemblySchema)),
  shown: z.number().int(),
  total: z.number().int(),
  molType: SourcedString.optional(),
  allCount: sourced(z.number().int()).optional(),
  levelCounts: list(sourced(LevelCountSchema)),
});
export type Genome = z.infer<typeof GenomeSchema>;

export const PatientInfoSchema = z.object({
  title: z.string(),
  url: z.string(),
  overview: z.string(),
  isGeneral: z.boolean(),
});

export const DiseaseSchema = z.object({
  name: z.string(),
  wikidataId: z.string(),
  icd10cm: list(z.string()),
  routes: list(SourcedString),
  sites: list(SourcedString),
  patientInfo: list(sourced(PatientInfoSchema)),
  prov: ProvenanceSchema,
});
export type Disease = z.infer<typeof DiseaseSchema>;

export const LinkOutSchema = z.object({ label: z.string(), url: z.string(), publisher: z.string() });
export type LinkOut = z.infer<typeof LinkOutSchema>;

export const FieldStatusSchema = z.object({
  field: z.string(),
  label: z.string(),
  tab: z.string(),
  status: z.enum(["filled", "notAvailable", "notApplicable"]),
  atOtherRank: z.boolean(),
});
export type FieldStatus = z.infer<typeof FieldStatusSchema>;

export const CoverageSchema = z.object({
  filled: z.number().int().nonnegative(),
  applicable: z.number().int().nonnegative(),
  perField: list(FieldStatusSchema),
});
export type Coverage = z.infer<typeof CoverageSchema>;

/** The whole profile (mirrors model.PathogenProfile). */
export const ProfileSchema = z.object({
  builtIn: z.object({ gatheredAt: z.string() }).nullish(),
  taxonId: TaxonIdSchema,
  rank: z.string(),
  scientificName: SourcedString,
  authority: z.string(),
  group: GroupSchema,
  names: z.object({ common: list(SourcedString), synonyms: list(sourced(SynonymSchema)) }),
  lineage: list(LineageNodeSchema),
  lineageProv: ProvenanceSchema,
  notes: list(z.object({ kind: z.string(), text: z.string() })),
  pathogenLists: list(ListMembershipSchema),
  summary: sourced(z.object({ title: z.string(), extract: z.string() })).optional(),
  genome: GenomeSchema,
  physical: z.object({
    gramStain: list(SourcedString),
    cellShape: list(SourcedString),
    motility: list(SourcedString),
    size: list(SourcedString),
  }),
  hosts: list(SourcedString),
  transmission: list(SourcedString),
  tissues: list(SourcedString),
  regionLinkOuts: list(LinkOutSchema),
  diseases: list(DiseaseSchema),
  treatment: z.object({
    bannerRequired: z.literal(true),
    summaries: list(sourced(z.object({ text: z.string(), disease: z.string() }))),
    linkOuts: list(LinkOutSchema),
  }),
  prevention: z.object({ vaccines: list(SourcedString), linkOuts: list(LinkOutSchema) }),
  coverage: CoverageSchema,
  conflicts: list(z.object({ field: z.string(), values: list(SourcedString) })),
  sources: list(ProvenanceSchema),
  errors: list(z.object({ section: z.string(), kind: z.string(), message: z.string() })),
});
export type Profile = z.infer<typeof ProfileSchema>;

/** Resolver output (mirrors resolve.Result). */
export const CandidateSchema = z.object({
  taxonId: TaxonIdSchema,
  name: z.string(),
  rank: z.string(),
  group: z.union([GroupSchema, z.literal("")]),
  lists: z.number().int().nonnegative(),
  origin: z.enum(["curatedList", "ncbiName", "ncbiSuggest"]),
  exact: z.boolean(),
  why: z.string(),
  note: z.string(),
});
export type Candidate = z.infer<typeof CandidateSchema>;

export const SearchResultSchema = z.object({
  query: z.string(),
  kind: z.enum(["unique", "ambiguous", "none"]),
  candidates: list(CandidateSchema),
  message: z.string(),
});
export type SearchResult = z.infer<typeof SearchResultSchema>;

/** Field-by-field comparison (mirrors compare.Comparison). */
export const CompareStatusSchema = z.enum([
  "same",
  "different",
  "missingA",
  "missingB",
  "missingBoth",
  "notComparable",
]);
export type CompareStatus = z.infer<typeof CompareStatusSchema>;
const CompareSideSchema = z.object({
  values: list(z.string()),
  sources: list(z.string()),
  atOtherRank: z.boolean(),
});
const CompareOrganismSchema = z.object({
  taxonId: TaxonIdSchema,
  name: z.string(),
  rank: z.string(),
  group: GroupSchema,
});
export const ComparisonSchema = z.object({
  a: CompareOrganismSchema,
  b: CompareOrganismSchema,
  warnings: list(z.string()),
  rows: list(
    z.object({
      field: z.string(),
      label: z.string(),
      tab: z.string(),
      status: CompareStatusSchema,
      note: z.string(),
      a: CompareSideSchema,
      b: CompareSideSchema,
    }),
  ),
});
export type Comparison = z.infer<typeof ComparisonSchema>;

/** Browse views (mirrors browse.Overview). */
const BrowseItemSchema = z.object({
  taxonId: TaxonIdSchema,
  name: z.string(),
  rank: z.string(),
  group: GroupSchema,
  lists: z.number().int(),
});
export type BrowseItem = z.infer<typeof BrowseItemSchema>;
export const BrowseSchema = z.object({
  basis: z.string(),
  total: z.number().int(),
  groups: list(z.object({ group: GroupSchema, count: z.number().int(), items: list(BrowseItemSchema) })),
  lists: list(
    z.object({
      id: z.string(),
      title: z.string(),
      publisher: z.string(),
      year: z.number().int(),
      url: z.string(),
      citation: z.string(),
      count: z.number().int(),
      members: list(
        BrowseItemSchema.extend({ tier: z.string(), listedAs: z.string(), viaMapping: z.string() }),
      ),
    }),
  ),
});
export type Browse = z.infer<typeof BrowseSchema>;

/** Lineage tree node (mirrors browse.Node); the root has taxonId 0. */
export interface TreeNode {
  taxonId: number;
  name: string;
  rank: string;
  inSeed: boolean;
  group: Group | "";
  lists: number;
  count: number;
  children: TreeNode[];
}
export const TreeNodeSchema: z.ZodType<TreeNode> = z.lazy(() =>
  z.object({
    taxonId: z.number().int().nonnegative(),
    name: z.string(),
    rank: z.string(),
    inSeed: z.boolean(),
    group: z.union([GroupSchema, z.literal("")]),
    lists: z.number().int(),
    count: z.number().int(),
    children: z
      .array(TreeNodeSchema)
      .nullable()
      .transform((v) => v ?? []),
  }),
);

/** Recents and favorites. */
export const LibraryItemSchema = z.object({
  taxonId: TaxonIdSchema,
  name: z.string(),
  group: z.union([GroupSchema, z.literal("")]),
  rank: z.string(),
  viewedAt: z.string(),
});
export type LibraryItem = z.infer<typeof LibraryItemSchema>;
export const LibrarySchema = z.object({
  version: z.literal(1),
  recents: list(LibraryItemSchema),
  favorites: list(LibraryItemSchema),
});
export type Library = z.infer<typeof LibrarySchema>;

/** A folder on the dashboard (a label; organisms can be in several). */
export const FolderSchema = z.object({
  id: z.string().regex(/^f[0-9]{1,6}$/),
  name: z.string().min(1),
  parentId: z.string(),
});
export type Folder = z.infer<typeof FolderSchema>;

const count = z.number().int().nonnegative();

/** A saved organism on the dashboard, with what it occupies in the cache. */
export const DashboardItemSchema = LibraryItemSchema.extend({
  firstViewedAt: z.string(),
  favorite: z.boolean(),
  folderIds: list(z.string()),
  filled: count,
  applicable: count,
  bytes: count,
  sharedBytes: count,
  entries: count,
  dataFrom: z.string(),
  outOfDate: z.boolean(),
  builtIn: z.boolean(),
});
export type DashboardItem = z.infer<typeof DashboardItemSchema>;

/** AppService.GetDashboard / EditLibrary. */
export const DashboardSchema = z.object({
  items: list(DashboardItemSchema),
  folders: list(FolderSchema),
  cacheBytes: count,
  cacheMax: z.number().int().positive(),
  limits: z.object({ maxDepth: z.number().int().positive(), maxFolderName: z.number().int().positive() }),
});
export type Dashboard = z.infer<typeof DashboardSchema>;

/** AppService.RefreshOrganism. */
export const RefreshResultSchema = z.object({ item: DashboardItemSchema, refreshed: count, kept: count });
export type RefreshResult = z.infer<typeof RefreshResultSchema>;

/** One change sent to AppService.EditLibrary (Go validates every field again). */
export type LibraryOp =
  | { kind: "createFolder"; parentId: string; name: string }
  | { kind: "renameFolder"; folderId: string; name: string }
  | { kind: "moveFolder"; folderId: string; parentId: string }
  | { kind: "deleteFolder"; folderId: string; withContents: boolean }
  | { kind: "setItemFolders"; taxonId: number; folderIds: string[] }
  | { kind: "moveItem"; taxonId: number; from: string; to: string }
  | { kind: "deleteItems"; taxonIds: number[] };

/** The typed error Go puts in a rejected call's `cause`. */
export const APIErrorSchema = z.object({
  kind: z.string(),
  message: z.string(),
  retryAfterSec: z.number().int().nonnegative(),
});

/** Cache counters from internal/cache.Stats. */
export const CacheStatsSchema = z.object({
  entries: z.number().int().nonnegative(),
  bytes: z.number().int().nonnegative(),
  maxBytes: z.number().int().positive(),
  hits: z.number().int().nonnegative(),
  staleHits: z.number().int().nonnegative(),
  misses: z.number().int().nonnegative(),
  evictions: z.number().int().nonnegative(),
  corrupt: z.number().int().nonnegative(),
  touchErrors: z.number().int().nonnegative(),
});
export type CacheStats = z.infer<typeof CacheStatsSchema>;

/** AppService.AppInfo. */
export const AppInfoSchema = z.object({
  name: z.string().min(1),
  version: z.string().min(1),
  goVersion: z.string(),
  platform: z.string(),
  apiHosts: list(z.string()),
  seedCount: z.number().int().nonnegative(),
  seedBuiltAt: z.string(),
  builtInCount: z.number().int().nonnegative(),
  builtInAt: z.string(),
});
export type AppInfo = z.infer<typeof AppInfoSchema>;

/** AppService.NetStatus. */
export const NetStatusSchema = z.object({
  offline: z.boolean(),
  forcedOffline: z.boolean(),
  cache: CacheStatsSchema,
});
export type NetStatus = z.infer<typeof NetStatusSchema>;

/** The three theme choices Go accepts. */
export const ThemeSchema = z.enum(["system", "light", "dark"]);
export type Theme = z.infer<typeof ThemeSchema>;

/** AppService.GetSettings. */
export const UISettingsSchema = z.object({ theme: ThemeSchema });
export type UISettings = z.infer<typeof UISettingsSchema>;

/** The "net:retry" event payload. */
export const NetRetryEventSchema = z.object({
  host: z.string(),
  reason: z.string(),
  waitMs: z.number().int().nonnegative(),
});
export type NetRetryEvent = z.infer<typeof NetRetryEventSchema>;

/** Menu commands Go may send on "menu:command". Unknown commands are rejected. */
export const MenuCommandSchema = z.enum([
  "export",
  "focus-search",
  "toggle-theme",
  "about",
  "data-sources",
  "cache-cleared",
  "cache-clear-failed",
]);
export type MenuCommand = z.infer<typeof MenuCommandSchema>;

/** One side-by-side comparison from AppService.CheckSource. */
export const LiveResultSchema = z.object({
  source: z.string(),
  checkedAt: z.string(),
  status: z.enum(["same", "differs", "failed"]),
  message: z.string(),
  fields: list(
    z.object({ label: z.string(), builtIn: list(z.string()), live: list(z.string()), differs: z.boolean() }),
  ),
});
export type LiveResult = z.infer<typeof LiveResultSchema>;

/** AppService.GetCurrentData. */
export const CurrentDataSchema = z.object({
  builtIn: z.boolean(),
  gatheredAt: z.string(),
  cards: list(
    z.object({
      source: z.object({ key: z.string(), label: z.string(), host: z.string(), needs: z.string() }),
      applicable: z.boolean(),
      reason: z.string(),
      last: LiveResultSchema.nullish(),
    }),
  ),
});
export type CurrentData = z.infer<typeof CurrentDataSchema>;
export type CurrentCard = CurrentData["cards"][number];
