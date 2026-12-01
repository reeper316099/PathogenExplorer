// Status bar: network state, cache size, and temporary messages such as
// "Rate limited by api.ncbi.nlm.nih.gov — retrying in 4 s".
import type { NetRetryEvent, NetStatus } from "../api/schemas";
import { el, formatBytes } from "./dom";

/** StatusView is the text the bar shows; computed by a pure function so it is easy to test. */
export interface StatusView {
  network: string;
  cache: string;
  tone: "ok" | "warn";
}

/** describeStatus turns NetStatus into the words in the status bar. */
export function describeStatus(s: NetStatus): StatusView {
  const network = s.forcedOffline
    ? "Offline mode — showing cached data only"
    : s.offline
      ? "Offline — showing cached data where available"
      : "Online";
  const c = s.cache;
  const cache = `Cache: ${String(c.entries)} ${c.entries === 1 ? "response" : "responses"}, ${formatBytes(c.bytes)} of ${formatBytes(c.maxBytes)}`;
  return { network, cache, tone: s.offline ? "warn" : "ok" };
}

/** describeRetry words a retry wait for people ("retrying in 4 s"). */
export function describeRetry(e: NetRetryEvent): string {
  const secs = Math.max(1, Math.ceil(e.waitMs / 1000));
  const why =
    e.reason === "rate_limited"
      ? "Rate limited by"
      : e.reason === "timeout"
        ? "Slow response from"
        : "Server problem at";
  return `${why} ${e.host} — retrying in ${String(secs)} s`;
}

/** StatusBar owns the DOM for the bar. */
export class StatusBar {
  readonly root: HTMLElement;
  private readonly networkEl: HTMLElement;
  private readonly cacheEl: HTMLElement;
  private readonly messageEl: HTMLElement;
  private clearTimer: number | undefined;

  /** constructor builds the bar's elements. */
  constructor() {
    this.networkEl = el("span", { class: "status-network" }, "Checking connection…");
    this.messageEl = el("span", { class: "status-message", role: "status" });
    this.cacheEl = el("span", { class: "status-cache" });
    this.root = el(
      "footer",
      { class: "status-bar", "aria-label": "Status" },
      this.networkEl,
      this.messageEl,
      this.cacheEl,
    );
  }

  /** update shows the latest network and cache state. */
  update(s: NetStatus): void {
    const v = describeStatus(s);
    this.networkEl.textContent = v.network;
    this.networkEl.dataset["tone"] = v.tone;
    this.cacheEl.textContent = v.cache;
  }

  /** showError reports that the status itself could not be read. */
  showError(message: string): void {
    this.networkEl.textContent = "Status unavailable";
    this.networkEl.dataset["tone"] = "warn";
    this.flash(message, 8000);
  }

  /** flash shows a temporary message that clears itself after ms milliseconds. */
  flash(message: string, ms: number): void {
    this.messageEl.textContent = message;
    window.clearTimeout(this.clearTimer);
    this.clearTimer = window.setTimeout(() => {
      this.messageEl.textContent = "";
    }, ms);
  }
}
