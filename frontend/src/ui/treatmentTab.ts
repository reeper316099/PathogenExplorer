// Treatment & Prevention tab. Safety rules (tested):
//   - The standing banner is always the first thing in the tab.
//   - Only short sentences taken verbatim from a named source (already filtered in Go for
//     numbers, doses, durations and schedules) are shown, each with its source and date.
//   - No generated or generic treatment text: with no verified summary the tab says so and offers
//     link-outs to the full guidance.
import type { Backend } from "../api/backend";
import type { Profile } from "../api/schemas";
import { el } from "./dom";
import { formatDate } from "./format";
import { linkButton, notAvailable, provLine, section, valueList } from "./widgets";

/** BANNER is the exact standing safety text. */
export const BANNER =
  "Educational reference only. Not medical advice. Treatment depends on the patient, the strain, and local resistance. Talk to a clinician.";

/** How many vaccines to show before "show all" (SARS-CoV-2 links dozens, many investigational). */
const VACCINE_PREVIEW = 12;

/** treatmentTab builds the tab. */
export function treatmentTab(backend: Backend, p: Profile): HTMLElement {
  const banner = el(
    "div",
    { class: "treatment-banner", role: "note", "data-testid": "treatment-banner" },
    el("strong", {}, "⚠ "),
    BANNER,
  );
  const summaries =
    p.treatment.summaries.length === 0
      ? el(
          "p",
          { class: "not-available" },
          el("span", { class: "na-label" }, "No verified summary in our sources."),
          " Use the links below for full, current guidance.",
        )
      : el(
          "ul",
          { class: "values treatment-summaries" },
          ...p.treatment.summaries.map((s) =>
            el(
              "li",
              { class: "treatment-summary" },
              el("blockquote", {}, `“${s.value.text}”`),
              el(
                "p",
                { class: "muted" },
                `About: ${s.value.disease}. Quoted from ${s.prov.source}, fetched ${formatDate(s.prov.fetchedAt)}. ${s.prov.note ?? ""}`,
              ),
              provLine(backend, s.prov),
            ),
          ),
        );
  const links = el(
    "ul",
    {},
    ...p.treatment.linkOuts.map((l) =>
      el("li", {}, linkButton(backend, l.label, l.url), el("span", { class: "muted" }, ` — ${l.publisher}`)),
    ),
  );
  const vaccines = p.prevention.vaccines;
  const vaccineList =
    vaccines.length <= VACCINE_PREVIEW
      ? valueList(backend, vaccines, "vaccines")
      : el(
          "div",
          {},
          valueList(backend, vaccines.slice(0, VACCINE_PREVIEW), "vaccines"),
          el(
            "details",
            {},
            el("summary", {}, `Show all ${String(vaccines.length)} linked vaccines`),
            valueList(backend, vaccines.slice(VACCINE_PREVIEW), "vaccines"),
          ),
        );
  return el(
    "div",
    { class: "tab-panel-body" },
    banner,
    section(
      "Treatment",
      el(
        "p",
        { class: "callout" },
        "Resistance varies by place and over time; see the linked guidance for current recommendations. This app never shows doses, regimens or schedules.",
      ),
      summaries,
      el("h3", {}, "Full guidance"),
      links,
    ),
    section(
      "Prevention",
      el("h3", {}, "Vaccines"),
      el(
        "p",
        { class: "muted" },
        "Linked in Wikidata (crowd-sourced). The list can include candidates that are not approved anywhere; check official guidance before relying on it.",
      ),
      vaccines.length === 0 ? notAvailable("vaccine links") : vaccineList,
      el("h3", {}, "More on prevention"),
      el("ul", {}, ...p.prevention.linkOuts.map((l) => el("li", {}, linkButton(backend, l.label, l.url)))),
    ),
  );
}
