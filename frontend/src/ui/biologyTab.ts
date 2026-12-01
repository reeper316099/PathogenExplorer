// Biology tab: structure and size fields, shown only where they apply to the organism's group
// and only from a verified source. Anything else is "not available" with an optional link-out.
import type { Backend } from "../api/backend";
import type { Profile, Sourced } from "../api/schemas";
import { el } from "./dom";
import { errorPanel, linkButton, notAvailable, provLine, section, valueList } from "./widgets";

/** conflictNote warns when sources disagree on a field (both values stay visible below). */
function conflictNote(p: Profile, field: string): HTMLElement | null {
  const c = p.conflicts.find((x) => x.field === field);
  if (!c) return null;
  return el(
    "div",
    { class: "callout conflict", role: "note" },
    `Sources disagree: ${c.values.map((v) => `“${v.value}” (${v.prov.source})`).join(" vs ")}. Both are shown; the app does not pick one.`,
  );
}

/** fieldBlock is a sub-heading plus its sourced values or "not available". */
function fieldBlock(
  backend: Backend,
  title: string,
  values: Sourced<string>[],
  what: string,
  extra?: Node | null,
): HTMLElement {
  return el(
    "div",
    { class: "field" },
    el("h3", {}, title),
    extra ?? el("span"),
    valueList(backend, values, what),
  );
}

/** biologyTab builds the tab for p's group. */
export function biologyTab(backend: Backend, p: Profile, onRetry: () => void): HTMLElement {
  const err = p.errors.find((e) => e.section === "biology");
  const ph = p.physical;
  const name = encodeURIComponent(p.scientificName.value);
  let body: HTMLElement;
  switch (p.group) {
    case "bacteria":
      body = section(
        "Cell structure",
        err ? errorPanel({ kind: err.kind, message: err.message, retryAfterSec: 0 }, onRetry) : el("span"),
        el(
          "p",
          { class: "muted" },
          "Curated values come from BacDive's record for the species' type strain (the reference strain the name is based on); other strains can differ.",
        ),
        fieldBlock(backend, "Gram stain", ph.gramStain, "Gram stain", conflictNote(p, "gramStain")),
        fieldBlock(backend, "Cell shape", ph.cellShape, "cell shape"),
        fieldBlock(backend, "Motility", ph.motility, "motility"),
        fieldBlock(backend, "Cell size", ph.size, "cell size"),
        el(
          "p",
          {},
          linkButton(
            backend,
            "Search BacDive for this species",
            `https://bacdive.dsmz.de/search?search=${name}`,
          ),
        ),
      );
      break;
    case "virus":
      body = section(
        "Virus particle",
        p.genome.molType
          ? el(
              "div",
              { class: "field" },
              el("h3", {}, "Genome type"),
              el("p", {}, p.genome.molType.value),
              provLine(backend, p.genome.molType.prov),
            )
          : el("div", { class: "field" }, el("h3", {}, "Genome type"), notAvailable("genome type")),
        fieldBlock(backend, "Virion size", ph.size, "virion size"),
        el(
          "p",
          { class: "muted" },
          "Gram stain, cell shape and motility describe cells and do not apply to viruses.",
        ),
        el(
          "p",
          {},
          linkButton(
            backend,
            "Look this virus up in ViralZone (SIB)",
            `https://viralzone.expasy.org/search?query=${name}`,
          ),
        ),
      );
      break;
    case "fungus":
    case "protozoan":
    case "helminth":
    case "other":
      body = section(
        "Size and structure",
        fieldBlock(backend, "Size", ph.size, "size"),
        el(
          "p",
          { class: "muted" },
          "Shape and size data for this group are not available from an open, verified source in this version; descriptions vary by life stage.",
        ),
      );
      break;
  }
  return el("div", { class: "tab-panel-body" }, body);
}
