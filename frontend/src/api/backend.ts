// The Backend interface is everything the UI may ask of Go. The real implementation
// (wailsBackend.ts) calls the generated bindings; tests and Playwright use a test double that
// implements the same interface, which is how UI flows are tested without a native window.
import type {
  AppInfo,
  Browse,
  TreeNode,
  Comparison,
  CurrentData,
  Dashboard,
  Group,
  Library,
  LibraryOp,
  LiveResult,
  MenuCommand,
  NetRetryEvent,
  NetStatus,
  Profile,
  RefreshResult,
  SearchResult,
  Theme,
  UISettings,
} from "./schemas";

/**
 * AppError is the one error shape the UI renders. `kind` is a network kind from Go
 * ("network_down", "rate_limited", "timeout", "server_error", "not_found", "canceled"),
 * "no_record", "invalid_argument", "internal", or "validation" (zod rejected the data).
 */
export interface AppError {
  kind: string;
  message: string;
  retryAfterSec: number;
}

/** Result is either data or an AppError; UI code never sees a thrown exception from the API. */
export type Result<T> = { ok: true; value: T } | { ok: false; error: AppError };

/** Cancellable is a result the caller may abandon (e.g. the user typed another letter). */
export interface Cancellable<T> {
  result: Promise<Result<T>>;
  cancel: () => void;
}

/** Unsubscribe stops an event subscription. */
export type Unsubscribe = () => void;

/** Backend lists every call and event the frontend uses. */
export interface Backend {
  search(query: string, group: Group | ""): Cancellable<SearchResult>;
  getProfile(taxonId: number): Cancellable<Profile>;
  compare(a: number, b: number): Cancellable<Comparison>;
  /** Saves the comparison as CSV via the native dialog; resolves to the path, or "" if canceled. */
  exportComparisonCSV(a: number, b: number): Promise<Result<string>>;
  browse(): Promise<Result<Browse>>;
  getTree(): Promise<Result<TreeNode>>;
  getCitation(taxonId: number): Promise<Result<string>>;
  /** Saves the profile as JSON via the native dialog; resolves to the path, or "" if canceled. */
  exportProfileJSON(taxonId: number): Promise<Result<string>>;
  /** Opens the OS print dialog ("Save as PDF" there makes the PDF). */
  printProfile(): Promise<Result<null>>;
  getLibrary(): Promise<Result<Library>>;
  toggleFavorite(taxonId: number): Promise<Result<boolean>>;
  /** The home dashboard: saved organisms with sizes, and folders. */
  getDashboard(): Promise<Result<Dashboard>>;
  /** The Current data tab's cards (no network). */
  getCurrentData(taxonId: number): Promise<Result<CurrentData>>;
  /** Asks one source for its current data; never changes the built-in data. */
  checkSource(taxonId: number, source: string): Cancellable<LiveResult>;
  /** Applies one folder or organism change; resolves to the updated dashboard. */
  editLibrary(op: LibraryOp): Promise<Result<Dashboard>>;
  /** Downloads a saved organism's data again (saved copies are kept if the network fails). */
  refreshOrganism(taxonId: number): Cancellable<RefreshResult>;
  appInfo(): Promise<Result<AppInfo>>;
  netStatus(): Promise<Result<NetStatus>>;
  setOfflineMode(on: boolean): Promise<Result<null>>;
  clearCache(): Promise<Result<null>>;
  openExternal(url: string): Promise<Result<null>>;
  getSettings(): Promise<Result<UISettings>>;
  setTheme(theme: Theme): Promise<Result<null>>;
  onNetRetry(handler: (e: NetRetryEvent) => void): Unsubscribe;
  onMenuCommand(handler: (c: MenuCommand) => void): Unsubscribe;
}

/** ok wraps a value. */
export function ok<T>(value: T): Result<T> {
  return { ok: true, value };
}

/** fail wraps an error. */
export function fail<T>(kind: string, message: string, retryAfterSec = 0): Result<T> {
  return { ok: false, error: { kind, message, retryAfterSec } };
}
