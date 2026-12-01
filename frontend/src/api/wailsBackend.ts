// Real Backend: calls the Wails-generated bindings and validates every reply with zod.
import { Events } from "@wailsio/runtime";
import * as App from "../../bindings/github.com/reeper316099/pathogenexplorer/appservice";
import { MenuCommand as MenuCommandEvent, NetRetry as NetRetryEvent } from "../../bindings/events";
import { fail, ok, type Backend, type Result } from "./backend";
import {
  AppInfoSchema,
  MenuCommandSchema,
  NetRetryEventSchema,
  NetStatusSchema,
  UISettingsSchema,
} from "./schemas";
import type { z } from "zod";

/** call runs a binding, converts a rejected promise into an AppError, and validates the reply. */
async function call<S extends z.ZodType>(
  fn: () => Promise<unknown>,
  schema: S,
): Promise<Result<z.output<S>>> {
  let raw: unknown;
  try {
    raw = await fn();
  } catch (e: unknown) {
    return fail("backend", e instanceof Error ? e.message : String(e));
  }
  const parsed = schema.safeParse(raw);
  if (!parsed.success) {
    return fail("validation", `Unexpected data from the app backend: ${parsed.error.message}`);
  }
  return ok(parsed.data);
}

/** callVoid runs a binding that returns nothing. */
async function callVoid(fn: () => Promise<unknown>): Promise<Result<null>> {
  try {
    await fn();
    return ok(null);
  } catch (e: unknown) {
    return fail("backend", e instanceof Error ? e.message : String(e));
  }
}

/** wailsBackend is the production Backend. */
export const wailsBackend: Backend = {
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
