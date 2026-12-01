// Renders the print layout to a PDF with Chromium's PDF engine. This verifies the print
// stylesheet and document; the native OS print dialog (which produces the user's PDF in the app)
// is not driven here.
import { expect, test } from "@playwright/test";

test("print layout renders the whole profile to PDF (Chromium)", async ({ page }) => {
  await page.goto("/test.html#/taxon/5833/overview");
  await page.locator(".export-menu summary").click();
  await page.getByRole("menuitem", { name: "Print / Save as PDF…" }).click();
  await expect(page.locator("#print-root")).toHaveCount(1);
  await page.emulateMedia({ media: "print" });
  await expect(page.locator("#app")).toBeHidden();
  await expect(page.locator("#print-root .treatment-banner")).toBeVisible();
  await page.screenshot({ path: "../docs/screenshots/19-print-preview-light.png" });
  const pdf = await page.pdf({
    path: "../docs/print-sample-plasmodium-falciparum.pdf",
    format: "Letter",
    printBackground: false,
  });
  expect(pdf.byteLength).toBeGreaterThan(20_000);
});
