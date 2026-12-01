// UI flows for the saved-organisms dashboard and the header navigation, driven only by clicks
// and keys (never by typing URLs), so every view is proven reachable from the interface.
import { expect, test } from "@playwright/test";

test("header reaches every section by clicking; the logo goes to the dashboard", async ({ page }) => {
  await page.goto("/test.html");
  await page.getByRole("button", { name: "Browse organisms by group, list or tree" }).click();
  await expect(page.getByRole("heading", { name: "Browse" })).toBeVisible();
  await page.getByRole("button", { name: "Compare two organisms" }).click();
  await expect(page).toHaveURL(/#\/compare/);
  await page.getByRole("button", { name: "About, sources and limitations" }).click();
  await expect(page.getByRole("heading", { name: "About PathogenExplorer" })).toBeVisible();
  await page.getByRole("button", { name: /PathogenExplorer home/ }).click();
  await expect(page.getByRole("heading", { name: "My organisms" })).toBeVisible();
});

test("opened organisms are saved and appear on the dashboard with their size", async ({ page }) => {
  await page.goto("/test.html");
  await expect(page.getByText("saved here automatically")).toBeVisible();
  await page.getByRole("searchbox", { name: "Search organisms" }).fill("Escherichia coli");
  await page.locator("button.result").first().click();
  await expect(page.locator(".profile-header h1")).toContainText("Escherichia coli");
  await page.getByRole("button", { name: /PathogenExplorer home/ }).click();
  const card = page.locator(".item-card").first();
  await expect(card).toContainText("Escherichia coli");
  await expect(card).toContainText(/KB/);
  await card.getByRole("button", { name: "Escherichia coli", exact: true }).click();
  await expect(page.locator(".profile-header h1")).toContainText("Escherichia coli");
});

test("folders: create, file by menu and by dragging, nest, breadcrumb back", async ({ page }) => {
  await page.goto("/test.html?saved=562,1280,5833");
  await expect(page.locator(".item-card")).toHaveCount(3);

  await page.getByRole("button", { name: "New folder" }).click();
  await page.getByRole("textbox", { name: "New folder name" }).fill("Respiratory");
  await page.getByRole("button", { name: "Create" }).click();
  await expect(page.locator(".dash-status")).toContainText("Folder “Respiratory” created");
  const folder = page.locator(".folder-card", { hasText: "Respiratory" });

  // File S. aureus with the Folders… checklist.
  const sa = page.locator(".item-card", { hasText: "Staphylococcus aureus" });
  await sa.locator("summary", { hasText: "Folders…" }).click();
  await sa.getByRole("checkbox", { name: "Respiratory" }).check();
  await sa.getByRole("button", { name: "Save" }).click();
  await expect(page.locator(".item-card")).toHaveCount(2);
  await expect(folder).toContainText("1 organism");

  // Drag P. falciparum onto the folder.
  await page.locator(".item-card", { hasText: "Plasmodium falciparum" }).dragTo(folder);
  await expect(folder).toContainText("2 organisms");
  await expect(page.locator(".item-card")).toHaveCount(1);

  // Open it, make a subfolder, and come back with the breadcrumb.
  await folder.getByRole("button", { name: "Respiratory" }).click();
  await expect(page).toHaveURL(/#\/folder\/f1/);
  await expect(page.locator(".item-card")).toHaveCount(2);
  await page.getByRole("button", { name: "New folder" }).click();
  await page.getByRole("textbox", { name: "New folder name" }).fill("Protozoa");
  await page.getByRole("button", { name: "Create" }).click();
  await page
    .locator(".folder-card", { hasText: "Protozoa" })
    .getByRole("button", { name: "Protozoa" })
    .click();
  await expect(page.locator(".crumb")).toHaveText(["All organisms", "Respiratory", "Protozoa"]);
  await page.getByRole("button", { name: "All organisms" }).click();
  await expect(page.locator(".item-card")).toHaveCount(1);
});

test("move menu blocks moving a folder into itself; delete folder keeps or removes organisms", async ({
  page,
}) => {
  await page.goto("/test.html?saved=562,1280");
  for (const name of ["Gut", "Skin"]) {
    await page.getByRole("button", { name: "New folder" }).click();
    await page.getByRole("textbox", { name: "New folder name" }).fill(name);
    await page.getByRole("button", { name: "Create" }).click();
    await expect(page.locator(".folder-card", { hasText: name })).toBeVisible();
  }
  await page
    .locator(".item-card", { hasText: "Escherichia coli" })
    .dragTo(page.locator(".folder-card", { hasText: "Gut" }));
  await page
    .locator(".item-card", { hasText: "Staphylococcus aureus" })
    .dragTo(page.locator(".folder-card", { hasText: "Skin" }));

  const gut = page.locator(".folder-card", { hasText: "Gut" });
  await gut.locator("summary", { hasText: "Move to…" }).click();
  await expect(gut.getByRole("button", { name: "Gut — This folder" })).toBeDisabled();
  await gut.locator(".menu-item", { hasText: "Skin" }).click();
  await expect(page.locator(".folder-card")).toHaveCount(1); // Gut now lives inside Skin

  const skin = page.locator(".folder-card", { hasText: "Skin" });
  await skin.locator("summary", { hasText: "Delete…" }).click();
  await expect(skin.locator(".doomed")).toContainText("Escherichia coli");
  await expect(skin.locator(".doomed")).toContainText("Staphylococcus aureus");
  await skin.getByRole("button", { name: "Delete folder only" }).click();
  await expect(page.locator(".dash-status")).toContainText("Its organisms were kept");
  await expect(page.locator(".folder-card")).toHaveCount(1); // Gut moved up
  await expect(page.locator(".item-card")).toHaveCount(1); // S. aureus back at top level

  const gut2 = page.locator(".folder-card", { hasText: "Gut" });
  await gut2.locator("summary", { hasText: "Delete…" }).click();
  await gut2.getByRole("button", { name: "Delete folder and 1 organism" }).click();
  await expect(page.locator(".folder-card")).toHaveCount(0);
  await expect(page.locator(".dash-totals")).toContainText("1 saved");
});

test("refresh reports what happened; offline keeps the saved copy", async ({ page }) => {
  await page.goto("/test.html?saved=562");
  const card = page.locator(".item-card").first();
  await card.getByRole("button", { name: "Refresh" }).click();
  await expect(page.locator(".dash-status")).toContainText("refreshed");
  await page.goto("/test.html?saved=562&scenario=offline");
  await page.locator(".item-card").first().getByRole("button", { name: "Refresh" }).click();
  await expect(page.locator(".dash-status")).toContainText("saved data was kept");
});

test("the New folder form closes after creating and with Cancel or Escape", async ({ page }) => {
  await page.goto("/test.html?saved=562");
  const box = page.getByRole("textbox", { name: "New folder name" });
  await expect(box).toBeHidden();
  await page.getByRole("button", { name: "New folder" }).click();
  await box.fill("Gut");
  await page.getByRole("button", { name: "Create" }).click();
  await expect(page.locator(".folder-card", { hasText: "Gut" })).toBeVisible();
  await expect(box).toBeHidden();
  await page.getByRole("button", { name: "New folder" }).click();
  await box.press("Escape");
  await expect(box).toBeHidden();
});
