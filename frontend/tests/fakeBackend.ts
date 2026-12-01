// In-memory Backend used by unit tests (and, in Phase 4, by Playwright through the dev server).
import { ok, type Backend } from "../src/api/backend";
import type { MenuCommand, NetRetryEvent, NetStatus, Theme } from "../src/api/schemas";

/** FakeBackend records calls and lets tests push events. */
export class FakeBackend implements Backend {
  theme: Theme = "system";
  offline = false;
  opened: string[] = [];
  status: NetStatus = {
    offline: false,
    forcedOffline: false,
    cache: {
      entries: 3,
      bytes: 2048,
      maxBytes: 200 * 1024 * 1024,
      hits: 1,
      staleHits: 0,
      misses: 2,
      evictions: 0,
      corrupt: 0,
      touchErrors: 0,
    },
  };
  private menuHandlers: ((c: MenuCommand) => void)[] = [];
  private retryHandlers: ((e: NetRetryEvent) => void)[] = [];

  appInfo = (): ReturnType<Backend["appInfo"]> =>
    Promise.resolve(
      ok({
        name: "PathogenExplorer",
        version: "test",
        goVersion: "go-test",
        platform: "test/test",
        apiHosts: ["api.ncbi.nlm.nih.gov"],
      }),
    );
  netStatus = (): ReturnType<Backend["netStatus"]> => Promise.resolve(ok(this.status));
  setOfflineMode = (on: boolean): ReturnType<Backend["setOfflineMode"]> => {
    this.offline = on;
    return Promise.resolve(ok(null));
  };
  clearCache = (): ReturnType<Backend["clearCache"]> => Promise.resolve(ok(null));
  openExternal = (url: string): ReturnType<Backend["openExternal"]> => {
    this.opened.push(url);
    return Promise.resolve(ok(null));
  };
  getSettings = (): ReturnType<Backend["getSettings"]> => Promise.resolve(ok({ theme: this.theme }));
  setTheme = (t: Theme): ReturnType<Backend["setTheme"]> => {
    this.theme = t;
    return Promise.resolve(ok(null));
  };
  onNetRetry = (h: (e: NetRetryEvent) => void): (() => void) => {
    this.retryHandlers.push(h);
    return () => {
      this.retryHandlers = this.retryHandlers.filter((x) => x !== h);
    };
  };
  onMenuCommand = (h: (c: MenuCommand) => void): (() => void) => {
    this.menuHandlers.push(h);
    return () => {
      this.menuHandlers = this.menuHandlers.filter((x) => x !== h);
    };
  };

  /** emitMenu simulates Go sending a menu command. */
  emitMenu(c: MenuCommand): void {
    for (const h of this.menuHandlers) h(c);
  }

  /** emitRetry simulates a net:retry event. */
  emitRetry(e: NetRetryEvent): void {
    for (const h of this.retryHandlers) h(e);
  }
}
