// Entry point: build the shell over the real Wails backend.
import { wailsBackend } from "./api/wailsBackend";
import { Shell } from "./ui/shell";

/** boot finds the root element and starts the shell; a missing root is a build error. */
function boot(): void {
  const root = document.getElementById("app");
  if (!root) throw new Error("index.html is missing #app");
  void new Shell(root, wailsBackend).start();
}

boot();
