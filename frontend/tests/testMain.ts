// Entry point for test.html (dev server only): the real shell over the fixture-backed test double.
// ?scenario=offline|ratelimited|genome-error|slow, ?theme=dark and ?saved=<ids> select behaviors
// for UI tests.
import "../src/styles/tokens.css";
import "../src/styles/base.css";
import "../src/styles/components.css";
import { Shell } from "../src/ui/shell";
import { FixtureBackend, type Scenario } from "./fixtureBackend";

const params = new URLSearchParams(location.search);
const scenario = (params.get("scenario") ?? "normal") as Scenario;
const backend = new FixtureBackend(scenario);
if (params.get("theme") === "dark") backend.theme = "dark";
// ?saved=562,1280 starts with those organisms already saved (dashboard tests and screenshots).
// ?builtin=562,5833 treats those organisms as built in.
for (const x of (params.get("builtin") ?? "").split(","))
  if (/^[0-9]{1,10}$/.test(x)) backend.builtIn.add(Number(x));
const saved = (params.get("saved") ?? "").split(",").filter((x) => /^[0-9]{1,10}$/.test(x));
backend.seedSaved(saved.map(Number));
const root = document.getElementById("app");
if (!root) throw new Error("test.html is missing #app");
void new Shell(root, backend).start();
// Exposed for Playwright assertions (e.g. which link-outs were requested).
(window as unknown as { __backend: FixtureBackend }).__backend = backend;
