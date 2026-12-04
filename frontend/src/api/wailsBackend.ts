// Real Backend: calls the Wails-generated bindings and validates every reply with zod.
import { Events } from "@wailsio/runtime";
import type { z } from "zod";
import * as App from "../../bindings/github.com/reeper316099/pathogenexplorer/appservice";
import { MenuCommand as MenuCommandEvent, NetRetry as NetRetryEvent } from "../../bindings/events";
import { fail, ok, type Backend, type Cancellable, type Result } from "./backend";
import { toError } from "./errors";
import {
  AppInfoSchema,
  BrowseSchema,
  TreeNodeSchema,
  ComparisonSchema,
  CurrentDataSchema,
  DashboardSchema,
  LibrarySchema,
  LiveResultSchema,
  RefreshResultSchema,
  type LibraryOp,
  MenuCommandSchema,
  NetRetryEventSchema,
  NetStatusSchema,
  ProfileSchema,
  SearchResultSchema,
  UISettingsSchema,
} from "./schemas";

/** validate checks a reply against its schema. */
function validate<S extends z.ZodType>(raw: unknown, schema: S): Result<z.output<S>> {
  const parsed = schema.safeParse(raw);
  if (!parsed.success)
    return fail("validation", `Unexpected data from the app backend: ${parsed.error.message}`);
  return ok(parsed.data);
}

/** call runs a binding and validates the reply. */
async function call<S extends z.ZodType>(
  fn: () => Promise<unknown>,
  schema: S,
): Promise<Result<z.output<S>>> {
  try {
    return validate(await fn(), schema);
  } catch (e: unknown) {
    return toError(e);
  }
}

/** stringCall runs a binding that returns a string (paths, citations). */
async function stringCall(fn: () => Promise<unknown>): Promise<Result<string>> {
  try {
    const v = await fn();
    return typeof v === "string" ? ok(v) : fail("validation", "Unexpected result type");
  } catch (e: unknown) {
    return toError(e);
  }
}

/** callVoid runs a binding that returns nothing. */
async function callVoid(fn: () => Promise<unknown>): Promise<Result<null>> {
  try {
    await fn();
    return ok(null);
  } catch (e: unknown) {
    return toError(e);
  }
}

/** cancellable wraps a Wails CancellablePromise so the caller can cancel; Go's ctx is then canceled. */
function cancellable<S extends z.ZodType>(
  start: () => Promise<unknown> & { cancel: () => void },
  schema: S,
): Cancellable<z.output<S>> {
  const p = start();
  return {
    result: p.then(
      (raw) => validate(raw, schema),
      (e: unknown) => toError<z.output<S>>(e),
    ),
    cancel: () => {
      p.cancel();
    },
  };
}

/** toWireOp fills every field Go's LibraryOp has, so each change is one fixed shape on the wire. */
function toWireOp(op: LibraryOp): Parameters<typeof App.EditLibrary>[0] {
  const wire = {
    kind: op.kind,
    folderId: "",
    parentId: "",
    name: "",
    taxonIds: [] as number[],
    folderIds: [] as string[],
    from: "",
    to: "",
    withContents: false,
  };
  switch (op.kind) {
    case "createFolder":
      return { ...wire, parentId: op.parentId, name: op.name };
    case "renameFolder":
      return { ...wire, folderId: op.folderId, name: op.name };
    case "moveFolder":
      return { ...wire, folderId: op.folderId, parentId: op.parentId };
    case "deleteFolder":
      return { ...wire, folderId: op.folderId, withContents: op.withContents };
    case "setItemFolders":
      return { ...wire, taxonIds: [op.taxonId], folderIds: op.folderIds };
    case "moveItem":
      return { ...wire, taxonIds: [op.taxonId], from: op.from, to: op.to };
    case "deleteItems":
      return { ...wire, taxonIds: op.taxonIds };
  }
}

/** wailsBackend is the production Backend. */
export const wailsBackend: Backend = {
  search: (query, group) => cancellable(() => App.Search(query, group), SearchResultSchema),
  getProfile: (taxonId) => cancellable(() => App.GetProfile(taxonId), ProfileSchema),
  compare: (a, b) => cancellable(() => App.Compare(a, b), ComparisonSchema),
  exportComparisonCSV: (a, b) => stringCall(() => App.ExportComparisonCSV(a, b)),
  browse: () => call(() => App.Browse(), BrowseSchema),
  getTree: () => call(() => App.GetTree(), TreeNodeSchema),
  getCitation: (id) => stringCall(() => App.GetCitation(id)),
  exportProfileJSON: (id) => stringCall(() => App.ExportProfileJSON(id)),
  printProfile: () => callVoid(() => App.PrintProfile()),
  getLibrary: () => call(() => App.GetLibrary(), LibrarySchema),
  toggleFavorite: async (taxonId) => {
    try {
      const v: unknown = await App.ToggleFavorite(taxonId);
      return typeof v === "boolean" ? ok(v) : fail("validation", "Unexpected favorite state");
    } catch (e: unknown) {
      return toError(e);
    }
  },
  getDashboard: () => call(() => App.GetDashboard(), DashboardSchema),
  editLibrary: (op) => call(() => App.EditLibrary(toWireOp(op)), DashboardSchema),
  refreshOrganism: (taxonId) => cancellable(() => App.RefreshOrganism(taxonId), RefreshResultSchema),
  getCurrentData: (id) => call(() => App.GetCurrentData(id), CurrentDataSchema),
  checkSource: (id, source) => cancellable(() => App.CheckSource(id, source), LiveResultSchema),
  appInfo: () => call(() => App.AppInfo(), AppInfoSchema),
  netStatus: () => call(() => App.NetStatus(), NetStatusSchema),
  setOfflineMode: (on) => callVoid(() => App.SetOfflineMode(on)),
  clearCache: () => callVoid(() => App.ClearCache()),
  openExternal: (url) => callVoid(() => App.OpenExternal(url)),
  getSettings: () => call(() => App.GetSettings(), UISettingsSchema),
  setTheme: (theme) => callVoid(() => App.SetTheme(theme)),
  onNetRetry: (handler) =>
    Events.On(NetRetryEvent, (ev) => {
      const parsed = NetRetryEventSchema.safeParse(ev.data);
      if (parsed.success) handler(parsed.data);
    }),
  onMenuCommand: (handler) =>
    Events.On(MenuCommandEvent, (ev) => {
      const parsed = MenuCommandSchema.safeParse(ev.data);
      if (parsed.success) handler(parsed.data);
    }),
};
