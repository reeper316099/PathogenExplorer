// Disease & Spread tab: diseases caused (each with its source and patient-level page), hosts,
// transmission routes, body sites and geographic regions. Crowd-sourced values carry their badge
// through provLine. No map: no verified open source for distribution exists in this version.
import type { Backend } from "../api/backend";
import type { Disease, Profile } from "../api/schemas";
import { el } from "./dom";
import { errorPanel, linkButton, notAvailable, provLine, section, valueList } from "./widgets";

/** diseaseCard renders one disease with codes, routes, sites and MedlinePlus pages. */
function diseaseCard(backend: Backend, d: Disease): HTMLElement {
  const info = d.patientInfo.map((pi) =>
    el(
      "div",
      { class: "patient-info" },
      el("h4", {}, linkButton(backend, `MedlinePlus: ${pi.value.title}`, pi.value.url)),
      pi.value.isGeneral
        ? el(
            "p",
            { class: "muted" },
            "This code maps only to a broad MedlinePlus topic, not a page about this specific disease.",
          )
        : null,
      ...pi.value.overview
        .split("\n\n")
        .filter((t) => t.trim() !== "")
        .map((t) => el("p", { class: "overview" }, t)),
      el("p", { class: "attribution" }, "Courtesy of MedlinePlus from the National Library of Medicine."),
      provLine(backend, pi.prov),
    ),
  );
  return el(
    "li",
    { class: "disease card" },
    el("h3", {}, d.name),
    provLine(backend, d.prov),
    d.icd10cm.length > 0
      ? el("p", { class: "muted" }, "ICD-10-CM: ", ...d.icd10cm.map((c) => el("code", { class: "code" }, c)))
      : null,
    d.routes.length > 0
      ? el("p", {}, "Transmission (recorded on the disease): ", d.routes.map((r) => r.value).join(", "))
      : null,
    d.sites.length > 0 ? el("p", {}, "Body sites: ", d.sites.map((s) => s.value).join(", ")) : null,
    ...info,
  );
}

/** diseaseTab builds the tab. */
export function diseaseTab(backend: Backend, p: Profile, onRetry: () => void): HTMLElement {
  const wdErr = p.errors.find((e) => e.section === "wikidata");
  const piErr = p.errors.find((e) => e.section === "patientInfo");
  const retry = (e: { kind: string; message: string }): HTMLElement =>
    errorPanel({ kind: e.kind, message: e.message, retryAfterSec: 0 }, onRetry);
  const diseases = section(
    "Diseases caused",
    wdErr ? retry(wdErr) : el("span"),
    piErr ? retry(piErr) : el("span"),
    p.diseases.length === 0
      ? notAvailable("disease links")
      : el("ul", { class: "disease-list" }, ...p.diseases.map((d) => diseaseCard(backend, d))),
    el(
      "p",
      { class: "muted" },
      "Disease links come from Wikidata's “has cause” statements (crowd-sourced). Patient pages come from MedlinePlus (U.S. National Library of Medicine).",
    ),
  );
  const regions = section(
    "Where it occurs",
    notAvailable("geographic distribution"),
    el(
      "p",
      { class: "muted" },
      "Distribution changes by place and over time, and no open source in this version gives verified region data, so no map or region list is shown. Check current public-health sources:",
    ),
    el("ul", {}, ...p.regionLinkOuts.map((l) => el("li", {}, linkButton(backend, l.label, l.url)))),
  );
  return el(
    "div",
    { class: "tab-panel-body" },
    diseases,
    section("Hosts", wdErr ? retry(wdErr) : el("span"), valueList(backend, p.hosts, "hosts")),
    section("How it spreads", valueList(backend, p.transmission, "transmission routes")),
    section("Body sites affected", valueList(backend, p.tissues, "body sites")),
    regions,
  );
}
