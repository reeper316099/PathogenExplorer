// Small reusable UI pieces: badges, provenance lines, "not available", link-outs, skeletons and
// error panels. Every function returns DOM built with textContent only.
import type { AppError, Backend } from "../api/backend";
import type { Group, Provenance, Sourced } from "../api/schemas";
import { el } from "./dom";
import { formatDate, groupLabel, kindLabel, relativeAge } from "./format";

/** kindBadge labels a value curated / crowd-sourced / derived. */
export function kindBadge(kind: Provenance["kind"]): HTMLElement {
  return el("span", { class: `badge kind-${kind}`, title: kindTitle(kind) }, kindLabel(kind));
}

/** kindTitle explains each source kind in one line (tooltip). */
function kindTitle(kind: Provenance["kind"]): string {
  switch (kind) {
    case "curated":
      return "Maintained by an expert organization";
    case "crowdsourced":
      return "Anyone can edit this source; check it before relying on it";
    case "derived":
      return "Calculated by this app from sourced numbers";
  }
}

/** groupBadge shows the group's color AND its name (color is never the only signal). */
export function groupBadge(group: Group | ""): HTMLElement {
  if (group === "") return el("span", { class: "badge" }, "Group unknown");
  return el(
    "span",
    { class: `badge group group-${group}` },
    el("span", { class: "dot", "aria-hidden": "true" }),
    groupLabel[group],
  );
}

/** rankBadge shows the NCBI rank, saying plainly when there is none. */
export function rankBadge(rank: string): HTMLElement {
  return el(
    "span",
    { class: "badge rank", title: "NCBI taxonomic rank" },
    rank === "no rank" ? "No rank (NCBI)" : `Rank: ${rank}`,
  );
}

/** linkButton opens an external page through Go's allowlisted opener (never navigates the webview). */
export function linkButton(
  backend: Backend,
  label: string,
  url: string,
  onError?: (e: AppError) => void,
): HTMLElement {
  const b = el(
    "button",
    { type: "button", class: "link", title: url, "aria-label": `${label} (opens in your browser)` },
    label,
    el("span", { "aria-hidden": "true" }, " ↗"),
  );
  b.addEventListener("click", () => {
    void backend.openExternal(url).then((r) => {
      if (!r.ok) onError?.(r.error);
    });
  });
  return b;
}

/** provLine is the compact "Source · date · badge" line under a value, with cache/rank notes. */
export function provLine(backend: Backend, p: Provenance): HTMLElement {
  const parts: (Node | string)[] = [
    linkButton(backend, p.source, p.url),
    ` · ${formatDate(p.fetchedAt)} `,
    kindBadge(p.kind),
  ];
  if (p.atRank)
    parts.push(
      el("span", { class: "badge rank-note" }, `known at ${p.atRank.rank} level (${p.atRank.name})`),
    );
  if (p.stale)
    parts.push(el("span", { class: "badge stale" }, `cached ${relativeAge(p.fetchedAt)}, offline`));
  else if (p.fromCache)
    parts.push(el("span", { class: "muted" }, ` · from cache, ${relativeAge(p.fetchedAt)}`));
  return el("div", { class: "prov" }, ...parts);
}

/** valueList renders sourced strings as a list, each with its provenance; empty → not available. */
export function valueList(backend: Backend, values: Sourced<string>[], label: string): HTMLElement {
  if (values.length === 0) return notAvailable(label);
  return el(
    "ul",
    { class: "values" },
    ...values.map((v) => el("li", {}, el("span", { class: "value" }, v.value), provLine(backend, v.prov))),
  );
}

/** notAvailable is the honest empty state, with the reminder that missing is not absent. */
export function notAvailable(what: string): HTMLElement {
  return el(
    "p",
    {
      class: "not-available",
      title: "Our sources have no verified value. This does not mean the fact does not exist.",
    },
    el("span", { class: "na-label" }, "Not available"),
    ` — no verified ${what} in our sources.`,
  );
}

/** skeleton shows shimmering placeholder lines while a panel loads (no fake data). */
export function skeleton(lines = 4): HTMLElement {
  const box = el("div", { class: "skeleton", "aria-busy": "true", "aria-label": "Loading" });
  for (let i = 0; i < lines; i++) box.append(el("div", { class: "skeleton-line" }));
  return box;
}

/** errorPanel shows a friendly message for an AppError, with a retry button when retry makes sense. */
export function errorPanel(error: AppError, onRetry?: () => void): HTMLElement {
  const box = el(
    "div",
    { class: `error-panel kind-${error.kind}`, role: "alert" },
    el("p", {}, describeError(error)),
  );
  if (onRetry && error.kind !== "invalid_argument" && error.kind !== "no_record") {
    const b = el("button", { type: "button", class: "button" }, "Retry");
    b.addEventListener("click", onRetry);
    box.append(b);
  }
  return box;
}

/** describeError words an AppError for people. */
export function describeError(e: AppError): string {
  switch (e.kind) {
    case "network_down":
      return "Offline — this hasn't been viewed before, so nothing is cached yet.";
    case "rate_limited":
      return e.retryAfterSec > 0
        ? `A data source asked us to slow down. Try again in ${String(e.retryAfterSec)} s.`
        : "A data source asked us to slow down. Try again shortly.";
    case "timeout":
      return "A data source took too long to answer.";
    case "server_error":
      return "A data source is having problems right now.";
    case "validation":
      return "The app received data in an unexpected shape. This has been logged.";
    default:
      return e.message;
  }
}

/** section wraps a titled card. */
export function section(title: string, ...children: Node[]): HTMLElement {
  return el("section", { class: "card panel" }, el("h2", {}, title), ...children);
}
