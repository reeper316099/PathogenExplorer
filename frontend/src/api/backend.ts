// The Backend interface is everything the UI may ask of Go. The real implementation
// (wailsBackend.ts) calls the generated bindings; tests and Playwright use a fake that implements
// the same interface, which is how UI flows are tested without a native window.
import type { AppInfo, MenuCommand, NetRetryEvent, NetStatus, Theme, UISettings } from "./schemas";

/** AppError is the one error shape the UI renders. */
export interface AppError {
  kind: "backend" | "validation";
  message: string;
}

/** Result is either data or an AppError; UI code never sees a thrown exception from the API. */
export type Result<T> = { ok: true; value: T } | { ok: false; error: AppError };

/** Unsubscribe stops an event subscription. */
export type Unsubscribe = () => void;

/** Backend lists every call and event the frontend uses. */
export interface Backend {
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
export function fail<T>(kind: AppError["kind"], message: string): Result<T> {
  return { ok: false, error: { kind, message } };
}
