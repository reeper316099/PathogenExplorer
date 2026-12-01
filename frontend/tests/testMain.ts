// Entry point for test.html (dev server only): the real shell over the fixture-backed test double.
// ?scenario=offline|ratelimited|genome-error|slow and ?theme=dark select behaviors for UI tests.
import "../src/styles/tokens.css";
import "../src/styles/base.css";
import "../src/styles/components.css";
import { Shell } from "../src/ui/shell";
import { FixtureBackend, type Scenario } from "./fixtureBackend";

const params = new URLSearchParams(location.search);
const scenario = (params.get("scenario") ?? "normal") as Scenario;
const backend = new FixtureBackend(scenario);
if (params.get("theme") === "dark") backend.theme = "dark";
const root = document.getElementById("app");
if (!root) throw new Error("test.html is missing #app");
void new Shell(root, backend).start();
// Exposed for Playwright assertions (e.g. which link-outs were requested).
(window as unknown as { __backend: FixtureBackend }).__backend = backend;
