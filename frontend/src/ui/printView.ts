// Print layout for the PDF export: the whole profile (every tab, the treatment banner included)
// stacked into one document that only the print stylesheet shows. The OS print dialog's
// "Save as PDF" turns it into the PDF; nothing here writes files.
import type { Backend } from "../api/backend";
import type { Profile } from "../api/schemas";
import { biologyTab } from "./biologyTab";
import { diseaseTab } from "./diseaseTab";
import { el } from "./dom";
import { formatDate, isItalicName } from "./format";
import { genomeTab } from "./genomeTab";
import { overviewTab } from "./overviewTab";
import { treatmentTab } from "./treatmentTab";

/** PRINT_ROOT_ID is the single container the print stylesheet shows. */
export const PRINT_ROOT_ID = "print-root";

/** buildPrintDocument creates the print-only document for p. */
export function buildPrintDocument(backend: Backend, p: Profile, citation: string): HTMLElement {
  const noop = (): void => undefined;
  const part = (title: string, body: HTMLElement): HTMLElement =>
    el("section", { class: "print-part" }, el("h2", {}, title), body);
  return el(
    "div",
    { id: PRINT_ROOT_ID, class: "print-only" },
    el(
      "header",
      {},
      el(
        "h1",
        {},
        el(isItalicName(p.rank, p.group) ? "em" : "span", {}, p.scientificName.value),
        p.authority ? ` ${p.authority}` : "",
      ),
      el(
        "p",
        {},
        `NCBI Taxonomy ID ${String(p.taxonId)} · ${p.rank} · ${p.group} · coverage ${String(p.coverage.filled)} of ${String(p.coverage.applicable)} fields · printed ${formatDate(new Date().toISOString())}`,
      ),
      el(
        "p",
        { class: "print-notice" },
        "Educational reference only. Not medical advice. Every value lists its source; “Not available” means our sources have no verified value.",
      ),
    ),
    part("Overview", overviewTab(backend, p, noop)),
    part("Genome", genomeTab(backend, p, noop)),
    part("Biology", biologyTab(backend, p, noop)),
    part("Disease & Spread", diseaseTab(backend, p, noop)),
    part("Treatment & Prevention", treatmentTab(backend, p)),
    el("footer", {}, el("h2", {}, "How to cite"), el("p", {}, citation)),
  );
}

/** printProfile mounts the print document (replacing any previous one) and opens the print dialog. */
export async function printProfile(backend: Backend, p: Profile): Promise<string | null> {
  const cite = await backend.getCitation(p.taxonId);
  const doc = buildPrintDocument(backend, p, cite.ok ? cite.value : "Citation unavailable.");
  // Collapsed <details> (e.g. long vaccine lists) cannot be opened by CSS, so open them for print.
  doc.querySelectorAll("details").forEach((d) => {
    d.open = true;
  });
  document.getElementById(PRINT_ROOT_ID)?.remove();
  document.body.append(doc);
  const r = await backend.printProfile();
  return r.ok ? null : r.error.message;
}
