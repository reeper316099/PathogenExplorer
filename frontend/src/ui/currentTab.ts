// The "Current data" tab. For a built-in organism, each card asks ONE source what it says today,
// only when the user presses its button, and shows that next to the data that shipped with the
// app. Nothing here ever changes the other tabs.
import type { Backend } from "../api/backend";
import type { CurrentCard, LiveResult, Profile } from "../api/schemas";
import { el } from "./dom";
import { formatDate, relativeAge } from "./format";
import { BANNER } from "./treatmentTab";
import { describeError, skeleton } from "./widgets";

/** currentTab builds the tab; the cards load without touching the network. */
export function currentTab(backend: Backend, p: Profile): HTMLElement {
  const root = el("div", { class: "current-data" }, skeleton(4));
  void backend.getCurrentData(p.taxonId).then((r) => {
    if (!r.ok) {
      root.replaceChildren(el("div", { class: "card" }, el("p", {}, describeError(r.error))));
      return;
    }
    if (!r.value.builtIn) {
      root.replaceChildren(
        el(
          "div",
          { class: "card" },
          el("h2", {}, "Current data"),
          el(
            "p",
            {},
            "This organism is not in the built-in set, so the other tabs already show data fetched from the sources. There is nothing to compare.",
          ),
        ),
      );
      return;
    }
    const cards = r.value.cards.map((c) => sourceCard(backend, p.taxonId, c));
    const all = el("button", { type: "button", class: "button" }, "Check all sources");
    all.addEventListener("click", () => {
      all.disabled = true;
      // One after another, so no source is asked in a burst.
      void cards
        .reduce((chain, c) => chain.then(c.check), Promise.resolve())
        .then(() => {
          all.disabled = false;
        });
    });
    root.replaceChildren(
      el(
        "div",
        { class: "card current-intro" },
        el("h2", {}, "Current data"),
        el(
          "p",
          {},
          `The other tabs show the data built into the app on ${formatDate(r.value.gatheredAt)}. Here you can ask a source what it says today. Nothing is fetched until you press a button, and the built-in data never changes.`,
        ),
        all,
      ),
      ...cards.map((c) => c.root),
    );
  });
  return root;
}

/** sourceCard is one source: its button and, once checked, the comparison. */
function sourceCard(
  backend: Backend,
  taxonId: number,
  c: CurrentCard,
): { root: HTMLElement; check: () => Promise<void> } {
  const body = el("div", { class: "check-body", "aria-live": "polite" });
  const button = el(
    "button",
    {
      type: "button",
      class: "button small",
      disabled: !c.applicable,
      "aria-label": `Check ${c.source.label}`,
    },
    "Check now",
  );
  const root = el(
    "section",
    { class: "card source-card", "data-source": c.source.key, "aria-label": c.source.label },
    el("div", { class: "source-head" }, el("h3", {}, c.source.label), button),
    el("p", { class: "muted" }, `Asks ${c.source.host}. ${c.source.needs}`),
    c.source.key === "medlineplus" ? el("p", { class: "treatment-banner", role: "note" }, BANNER) : null,
    body,
  );
  if (!c.applicable) body.append(el("p", { class: "muted" }, c.reason));
  else if (c.last) showResult(body, c.last);
  else body.append(el("p", { class: "muted" }, "Not checked yet."));

  const check = async (): Promise<void> => {
    if (!c.applicable) return;
    button.disabled = true;
    button.textContent = "Checking…";
    const r = await backend.checkSource(taxonId, c.source.key).result;
    button.disabled = false;
    button.textContent = "Check again";
    if (r.ok) showResult(body, r.value);
    else body.replaceChildren(el("p", { class: "check-status failed" }, describeError(r.error)));
  };
  button.addEventListener("click", () => void check());
  return { root, check };
}

/** showResult draws one check: the verdict, then built-in and current values side by side. */
function showResult(body: HTMLElement, r: LiveResult): void {
  const when = `Checked ${relativeAge(r.checkedAt)}`;
  if (r.status === "failed") {
    body.replaceChildren(
      el("p", { class: "check-status failed" }, `Could not check. ${r.message} Nothing was changed.`),
    );
    return;
  }
  const verdict = r.status === "same" ? "Same as the built-in data." : "Different from the built-in data.";
  const values = (list: string[]): HTMLElement =>
    list.length
      ? el("ul", {}, ...list.map((v) => el("li", {}, v)))
      : el("span", { class: "muted" }, "Not available");
  const table = (fields: LiveResult["fields"]): HTMLElement =>
    el(
      "table",
      { class: "data-table check-table" },
      el("thead", {}, el("tr", {}, ...["", "Built in", "Current"].map((h) => el("th", { scope: "col" }, h)))),
      el(
        "tbody",
        {},
        ...fields.map((f) =>
          el(
            "tr",
            { class: f.differs ? "differs" : undefined },
            el(
              "th",
              { scope: "row" },
              f.label,
              f.differs ? el("span", { class: "badge stale" }, "Differs") : null,
            ),
            el("td", {}, values(f.builtIn)),
            el("td", {}, values(f.live)),
          ),
        ),
      ),
    );
  const changed = r.fields.filter((f) => f.differs);
  const same = r.fields.filter((f) => !f.differs);
  body.replaceChildren(
    el("p", { class: `check-status ${r.status}` }, verdict, el("span", { class: "muted" }, ` ${when}.`)),
    ...(changed.length ? [table(changed)] : []),
    ...(same.length
      ? [el("details", {}, el("summary", {}, `Unchanged (${String(same.length)})`), table(same))]
      : []),
  );
}
