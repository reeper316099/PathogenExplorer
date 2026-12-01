# Seed verifier: resolve each organism via NCBI Datasets, check disease->organism evidence pages,
# and write seed-pathogens.json plus a mismatch report. Polite: ~3 req/s NCBI, 1 req/s others.
import json, re, sys, time, html, urllib.request, urllib.parse, datetime
sys.path.insert(0, "."); import sources as S
UA = "PathogenExplorer/0.0.1-dev"
def fetch(url, accept="application/json"):
    req = urllib.request.Request(url, headers={"User-Agent": UA, "Accept": accept})
    try:
        with urllib.request.urlopen(req, timeout=40) as r: return r.status, r.read()
    except urllib.error.HTTPError as e: return e.code, b""
def group_of(t):
    c = t.get("classification", {}); dom = c.get("domain", {}).get("name"); king = c.get("kingdom", {}).get("name"); ph = c.get("phylum", {}).get("name")
    if dom == "Bacteria": return "bacteria"
    if "acellular_root" in c or dom == "Viruses": return "virus"
    if king == "Fungi": return "fungus"
    if king == "Metazoa": return "helminth" if ph in ("Nematoda", "Platyhelminthes") else "other"
    if dom == "Eukaryota": return "protozoan"
    return "other"
orgs = {}
def norm(e):
    """Apply spelling corrections, query renames and evidence alternatives to one source row."""
    lid, tier, listed, name, ev = e
    corr = None
    if name in S.SPELLING: corr = {"listed": name, "corrected": S.SPELLING[name]}; name = S.SPELLING[name]
    if name in S.RENAME_QUERY and lid == "cdc-nndss-2026": name = S.RENAME_QUERY[name]; ev = S.RICKETTSIA_EVIDENCE
    evs = [ev] if ev else []
    if ev: evs += S.EVIDENCE_ALT.get(name, [])
    return lid, tier, listed, name, evs, corr
ROWS = [norm(e) for e in S.E]
for name in sorted({r[3] for r in ROWS}):
    st, body = fetch("https://api.ncbi.nlm.nih.gov/datasets/v2/taxonomy/taxon/" + urllib.parse.quote(name) + "/dataset_report"); time.sleep(0.34)
    r = json.loads(body)["reports"][0] if st == 200 else {"errors": [{"reason": f"HTTP {st}"}]}
    if "errors" in r: orgs[name] = {"error": r["errors"][0]["reason"]}; continue
    t = r["taxonomy"]
    orgs[name] = {"taxId": t["tax_id"], "rank": (t.get("rank") or "NO_RANK").lower(), "scientificName": t["current_scientific_name"]["name"], "group": group_of(t)}
ev_ok = {}
for url, term in sorted({ev for r in ROWS for ev in r[4]}):
    st, body = fetch(url, "text/html"); time.sleep(1.0)
    text = re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", body.decode("utf-8", "ignore"))))
    ev_ok[(url, term)] = (st, st == 200 and term.lower() in text.lower())
entries, problems = {}, []
for list_id, tier, listed, name, evs, corr in ROWS:
    o = orgs[name]
    if "error" in o: problems.append(f"NOT FOUND in NCBI: {name!r} ({list_id}: {listed}) -> {o['error'][:80]}"); continue
    ev = next((x for x in evs if ev_ok[x][1]), None)
    if evs and not ev: problems.append(f"MAPPING DROPPED (no evidence page names it): {list_id} '{listed}' -> {name}"); continue
    if o["scientificName"] != name: problems.append(f"NAME DIFFERS: queried {name!r} -> NCBI current {o['scientificName']!r} (taxid {o['taxId']})")
    e = entries.setdefault(o["taxId"], {"taxId": o["taxId"], "scientificName": o["scientificName"], "rank": o["rank"], "group": o["group"], "lists": []})
    m = {"listId": list_id, "tier": tier, "listedAs": listed}
    if corr: m["spellingCorrection"] = corr
    if ev: m["mappingEvidence"] = {"url": ev[0], "term": ev[1]}
    if m not in e["lists"]: e["lists"].append(m)
out = {"schemaVersion": 1, "generatedAt": datetime.date.today().isoformat(), "generator": "tools/buildseed (Phase 1 prototype: scratch/seed/verify.py)",
       "lists": S.LISTS, "entries": sorted(entries.values(), key=lambda x: x["scientificName"].lower())}
json.dump(out, open("seed-pathogens.json", "w"), indent=1, ensure_ascii=False)
print(len(out["entries"]), "entries;", sum(len(x["lists"]) for x in out["entries"]), "list memberships")
from collections import Counter; print(Counter(x["group"] for x in out["entries"])); print(Counter(x["rank"] for x in out["entries"]))
print("\n".join(sorted(set(problems))))
