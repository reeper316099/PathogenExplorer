// Small, pure formatting helpers (unit-tested). Kept apart from DOM code so the rules are easy to read.
import type { Group } from "../api/schemas";

/** Group labels shown next to the group color (color is never the only signal). */
export const groupLabel: Record<Group, string> = {
  bacteria: "Bacterium",
  virus: "Virus",
  fungus: "Fungus",
  protozoan: "Protozoan",
  helminth: "Helminth (parasitic worm)",
  other: "Other",
};

/** One plain sentence explaining each group, for the Overview tab. */
export const groupExplanation: Record<Group, string> = {
  bacteria: "Bacteria are single-celled organisms without a nucleus.",
  virus: "Viruses are not cells; they can only copy themselves inside a host cell.",
  fungus: "Fungi include single-celled yeasts and thread-forming molds.",
  protozoan:
    "Protozoa are single-celled organisms with a nucleus (a traditional grouping, not a single branch of the tree of life).",
  helminth: "Helminths are parasitic worms such as roundworms, tapeworms and flukes.",
  other: "This organism does not fall into the five groups the app focuses on.",
};

/** Ranks at which scientific names are written in italics (genus and below, plus ICTV virus taxa). */
const italicRanks = new Set([
  "genus",
  "subgenus",
  "species",
  "subspecies",
  "species group",
  "species subgroup",
  "varietas",
  "forma",
]);

/**
 * isItalicName follows naming convention: genus-and-below names are italic for cellular
 * organisms; for viruses, ICTV taxa (genus, species) are italic but "no rank" names such as
 * "Influenza A virus" are ordinary English names and stay roman.
 */
export function isItalicName(rank: string, group: Group | ""): boolean {
  if (group === "virus") return rank === "species" || rank === "genus" || rank === "subgenus";
  return italicRanks.has(rank);
}

/** formatBp renders a genome size: 4,641,652 bp (4.64 Mb). */
export function formatBp(bp: number): string {
  const exact = `${bp.toLocaleString("en-US")} bp`;
  if (bp >= 1_000_000) return `${exact} (${(bp / 1_000_000).toFixed(2)} Mb)`;
  if (bp >= 1_000) return `${exact} (${(bp / 1_000).toFixed(1)} kb)`;
  return exact;
}

/** formatCount renders integers with thousands separators. */
export function formatCount(n: number): string {
  return n.toLocaleString("en-US");
}

/** relativeAge says how long ago an ISO time was ("3 days ago"), for cache labels. */
export function relativeAge(iso: string, now: Date = new Date()): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "at an unknown time";
  const s = Math.max(0, Math.round((now.getTime() - t) / 1000));
  if (s < 60) return "just now";
  const units: [number, string][] = [
    [60 * 60 * 24 * 365, "year"],
    [60 * 60 * 24 * 30, "month"],
    [60 * 60 * 24, "day"],
    [60 * 60, "hour"],
    [60, "minute"],
  ];
  for (const [size, name] of units) {
    if (s >= size) {
      const n = Math.floor(s / size);
      return `${String(n)} ${name}${n === 1 ? "" : "s"} ago`;
    }
  }
  return "just now";
}

/** formatDate renders an ISO time as a date for provenance lines (2026-12-01). */
export function formatDate(iso: string): string {
  const t = Date.parse(iso);
  return Number.isNaN(t) ? "unknown date" : new Date(t).toISOString().slice(0, 10);
}

/** levelLabel turns NCBI's snake_case assembly levels into words. */
export function levelLabel(level: string): string {
  const s = level.replace(/_/g, " ");
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** kindLabel is the badge text for a source kind. */
export function kindLabel(kind: "curated" | "crowdsourced" | "derived"): string {
  return kind === "crowdsourced" ? "crowd-sourced" : kind;
}
