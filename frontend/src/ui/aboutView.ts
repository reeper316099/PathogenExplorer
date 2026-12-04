// About / Limitations page: what the app is, the educational-use statement, every data source
// with its licence and required attribution, and the honest limitations.
import type { Backend } from "../api/backend";
import { el } from "./dom";
import { linkButton, notAvailable } from "./widgets";

/** One row per data source, mirroring DATA-SOURCES.md (verified 2026-11-30). */
const SOURCES: {
  name: string;
  use: string;
  kind: string;
  licence: string;
  attribution: string;
  url: string;
}[] = [
  {
    name: "NCBI Taxonomy and NCBI Datasets",
    use: "Names, synonyms, rank, lineage, genome assemblies",
    kind: "curated",
    licence:
      "NCBI places no restrictions on use of its data; some submitters may hold rights in their submissions.",
    attribution: "Courtesy of the U.S. National Library of Medicine (NLM requests acknowledgment).",
    url: "https://www.ncbi.nlm.nih.gov/home/about/policies/",
  },
  {
    name: "Wikidata",
    use: "Links between organisms, diseases, hosts, transmission routes and codes",
    kind: "crowd-sourced",
    licence: "CC0 1.0 (structured data).",
    attribution: "No attribution required; credited as a courtesy.",
    url: "https://www.wikidata.org/wiki/Wikidata:Copyright",
  },
  {
    name: "Wikipedia (English)",
    use: "Short encyclopedia summary, shown unmodified",
    kind: "crowd-sourced",
    licence: "CC BY-SA 4.0.",
    attribution: "Each summary links to its article and to the licence.",
    url: "https://en.wikipedia.org/wiki/Wikipedia:Reusing_Wikipedia_content",
  },
  {
    name: "MedlinePlus (NLM)",
    use: "Patient-level disease pages and short, filtered treatment sentences",
    kind: "curated",
    licence: "Health-topic summaries are public domain (U.S. government work). No MedlinePlus logo is used.",
    attribution: "“Courtesy of MedlinePlus from the National Library of Medicine.”",
    url: "https://medlineplus.gov/about/using/usingcontent/",
  },
  {
    name: "BacDive (DSMZ)",
    use: "Gram stain, cell shape and motility of bacterial type strains",
    kind: "curated",
    licence: "CC BY 4.0.",
    attribution: "BacDive, DSMZ — cited on every value.",
    url: "https://bacdive.dsmz.de/about",
  },
  {
    name: "CDC and WHO",
    use: "Link-outs only (their terms do not allow republishing their text here)",
    kind: "curated",
    licence: "CDC syndication terms forbid redistribution; WHO publications are CC BY-NC-SA 3.0 IGO.",
    attribution: "Shown as links to the original pages.",
    url: "https://www.cdc.gov/other/agencymaterials.html",
  },
];

/** LIMITATIONS are stated plainly in the app, not only in the README. */
const LIMITATIONS = [
  "This is an educational reference, not medical advice. Treatment depends on the patient, the strain and local resistance. Talk to a clinician.",
  "“Not available” means our sources have no verified value, not that the fact does not exist.",
  "Information for a species may not hold for a strain or variant, and vice versa. Every record shows its rank.",
  "Taxonomy changes: organisms are renamed, split and merged. Former names are shown as synonyms from NCBI.",
  "Crowd-sourced data (Wikidata, Wikipedia) is labeled and may contain errors.",
  "Resistance and geographic distribution change by place and over time; the app shows no automated geography in this version.",
  "Being on a curated list is a fact about the list. Taxonomy alone never makes an organism “a pathogen”.",
];

/** aboutView renders the page. */
export function aboutView(backend: Backend): HTMLElement {
  const info = el("div", {}, el("p", { class: "muted" }, "Loading build information…"));
  void backend.appInfo().then((r) => {
    if (!r.ok) {
      info.replaceChildren(notAvailable("build information"));
      return;
    }
    const v = r.value;
    info.replaceChildren(
      el(
        "dl",
        { class: "facts" },
        el("dt", {}, "Version"),
        el("dd", {}, v.version),
        el("dt", {}, "Platform"),
        el("dd", {}, v.platform),
        el("dt", {}, "Built with"),
        el("dd", {}, v.goVersion),
        el("dt", {}, "Built-in data"),
        el(
          "dd",
          {},
          v.builtInCount
            ? `${String(v.builtInCount)} organisms, gathered ${v.builtInAt.slice(0, 10)}`
            : "None",
        ),
        el("dt", {}, "Curated seed list"),
        el("dd", {}, `${String(v.seedCount)} organisms, generated ${v.seedBuiltAt}`),
        el("dt", {}, "Hosts contacted"),
        el("dd", {}, ...v.apiHosts.map((h) => el("code", { class: "host" }, h))),
      ),
    );
  });
  return el(
    "div",
    { class: "about" },
    el(
      "section",
      { class: "card" },
      el("h1", {}, "About PathogenExplorer"),
      el("p", { class: "safety-note" }, "Educational reference only. Not medical advice."),
      el(
        "p",
        {},
        "Look up an infectious organism and see what it is, how big its genome is, what it infects, how it spreads and how it is treated — with the source of every fact visible and every gap shown honestly.",
      ),
      info,
      el(
        "p",
        { class: "muted" },
        "Code: MIT licence. Data and text belong to their providers under their own licences, listed below.",
      ),
    ),
    el(
      "section",
      { class: "card" },
      el("h2", {}, "Limitations"),
      el("ul", {}, ...LIMITATIONS.map((l) => el("li", {}, l))),
    ),
    el(
      "section",
      { class: "card" },
      el("h2", {}, "Data sources, licences and attribution"),
      el(
        "table",
        { class: "data-table" },
        el(
          "thead",
          {},
          el(
            "tr",
            {},
            ...["Source", "Used for", "Kind", "Licence / terms", "Attribution"].map((h) =>
              el("th", { scope: "col" }, h),
            ),
          ),
        ),
        el(
          "tbody",
          {},
          ...SOURCES.map((s) =>
            el(
              "tr",
              {},
              el("td", {}, linkButton(backend, s.name, s.url)),
              el("td", {}, s.use),
              el("td", {}, s.kind),
              el("td", {}, s.licence),
              el("td", {}, s.attribution),
            ),
          ),
        ),
      ),
    ),
  );
}
