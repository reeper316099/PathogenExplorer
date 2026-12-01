// Tiny DOM helper. All text goes through textContent, never innerHTML, so data from any source
// is always shown as text and can never inject markup or scripts.

/** Attributes accepted by el(); values are set with setAttribute. */
export type Attrs = Record<string, string | boolean | undefined>;

/** Child is a node or text (text becomes a Text node). */
export type Child = Node | string | null | undefined | false;

/** el creates an element with attributes and children. Boolean true sets an empty attribute. */
export function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  attrs: Attrs = {},
  ...children: Child[]
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    if (value === undefined || value === false) continue;
    node.setAttribute(name, value === true ? "" : value);
  }
  for (const c of children) {
    if (c === null || c === undefined || c === false) continue;
    node.append(typeof c === "string" ? document.createTextNode(c) : c);
  }
  return node;
}

/** formatBytes renders a byte count for people (1.2 MB). */
export function formatBytes(n: number): string {
  if (n < 1024) return `${String(n)} B`;
  const units = ["KB", "MB", "GB"];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(1)} ${units[i] ?? "GB"}`;
}
