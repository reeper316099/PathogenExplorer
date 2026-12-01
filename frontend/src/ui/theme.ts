// Theme handling: the saved choice is "system", "light" or "dark"; what the page actually uses is
// always "light" or "dark", resolved from the OS preference when the choice is "system".
import type { Theme } from "../api/schemas";

/** Resolved is what CSS sees in [data-theme]. */
export type Resolved = "light" | "dark";

/** resolveTheme turns a saved choice into the theme to render. */
export function resolveTheme(choice: Theme, osPrefersDark: boolean): Resolved {
  if (choice === "system") return osPrefersDark ? "dark" : "light";
  return choice;
}

/** nextTheme is what Ctrl/Cmd+D switches to: the opposite of what is on screen, made explicit. */
export function nextTheme(current: Resolved): Theme {
  return current === "dark" ? "light" : "dark";
}

/** applyTheme sets data-theme on <html> so tokens.css picks the right palette. */
export function applyTheme(root: HTMLElement, resolved: Resolved): void {
  root.dataset["theme"] = resolved;
}

/** osPrefersDark reads the OS preference (false when unavailable, e.g. in tests). */
export function osPrefersDark(): boolean {
  return typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: dark)").matches;
}
