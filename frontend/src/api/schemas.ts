// zod schemas for every value that crosses from Go into the frontend. The Go structs are the
// source of truth (Wails generates matching TS interfaces); these schemas re-check the data at
// runtime so a mismatch shows up as a clear error instead of a broken screen.
import { z } from "zod";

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

/** AppService.AppInfo. Go may send null for an empty slice, so it is normalized to []. */
export const AppInfoSchema = z.object({
  name: z.string().min(1),
  version: z.string().min(1),
  goVersion: z.string(),
  platform: z.string(),
  apiHosts: z
    .array(z.string())
    .nullable()
    .transform((h) => h ?? []),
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
