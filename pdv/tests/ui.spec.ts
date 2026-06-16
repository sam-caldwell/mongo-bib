// PDV: browser-level smoke test of the SpecifyJS SPA against the live local UI
// container (which talks to the live API). Verifies the app boots, the dark-mode
// theme toggle works and persists, and the full create -> detail -> delete entry
// lifecycle round-trips through the dynamic form. URLs use hash routing (#/...),
// SpecifyJS's native router.
import { test, expect } from "@playwright/test";

const UI_BASE = process.env.UI_BASE ?? "http://ui:5173";

// Browser-level smoke test of the SpecifyJS SPA: list -> create (misc, no FK
// requirements) -> detail -> delete.
test.describe("UI", () => {
  test("home page loads", async ({ page }) => {
    const res = await page.goto(UI_BASE);
    expect(res?.status()).toBe(200);
    await expect(page.getByRole("heading", { name: "mongo-bib" })).toBeVisible();
  });

  test("dark-mode toggle re-themes <html> and persists", async ({ page }) => {
    // Force a deterministic starting point regardless of the runner's OS theme.
    await page.emulateMedia({ colorScheme: "light" });
    await page.goto(UI_BASE);

    const html = page.locator("html");
    const toggle = page.getByTestId("theme-toggle");
    const body = page.locator("body");

    // System default with a light OS preference resolves to light.
    await expect(html).toHaveAttribute("data-theme", "light");
    await expect(toggle).toHaveAttribute("data-mode", "system");
    const lightBg = await body.evaluate(
      (el) => getComputedStyle(el).backgroundColor,
    );

    // system -> light -> dark. Assert the canvas actually re-themes (computed
    // background changes), not merely that an attribute flips.
    await toggle.click();
    await expect(toggle).toHaveAttribute("data-mode", "light");
    await toggle.click();
    await expect(toggle).toHaveAttribute("data-mode", "dark");
    await expect(html).toHaveAttribute("data-theme", "dark");
    const darkBg = await body.evaluate(
      (el) => getComputedStyle(el).backgroundColor,
    );
    expect(darkBg).not.toBe(lightBg);

    // Explicit dark choice survives a reload (localStorage persistence).
    await page.reload();
    await expect(page.getByTestId("theme-toggle")).toHaveAttribute(
      "data-mode",
      "dark",
    );
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  });

  test("create -> detail -> delete lifecycle", async ({ page }) => {
    const citekey = `ui-smoke-${Date.now()}`;
    const title = `UI Smoke ${citekey}`;

    // List view.
    await page.goto(UI_BASE);
    await page.getByRole("button", { name: "New entry" }).click();
    await expect(page).toHaveURL(/#\/entries\/new$/);

    // Fill the dynamic form. Default entry_type is `misc` (no FK requirements).
    await page.getByLabel("Citekey *").fill(citekey);
    await page.getByLabel("Title", { exact: false }).first().fill(title);
    await page.getByRole("button", { name: "Create" }).click();

    // Navigates to the detail page on success.
    await expect(page).toHaveURL(/#\/entries\/[a-f0-9]+$/, { timeout: 10_000 });
    await expect(page.getByRole("heading", { name: title })).toBeVisible();

    // Back to list; the new entry is visible and links to detail.
    await page.getByRole("link", { name: "Back to list" }).click();
    await expect(page).toHaveURL(/#\/$/);
    await page.getByPlaceholder("title, publication, keyword").fill(citekey);
    const row = page.getByText(title, { exact: false }).first();
    await expect(row).toBeVisible({ timeout: 10_000 });

    // Delete via the row button + modal confirm.
    await page.getByRole("button", { name: "Delete" }).first().click();
    await page.getByRole("button", { name: "Delete" }).last().click();

    // Entry no longer present after refresh.
    await expect(page.getByText(title, { exact: false })).toHaveCount(0, {
      timeout: 10_000,
    });
  });
});
