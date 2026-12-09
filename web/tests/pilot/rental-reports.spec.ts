import { expect, test } from "@playwright/test";
import type { MetrolistOpportunity, RuralProject } from "../../lib/models";

test("Boston applications match the publisher link and advertised price", async ({ page, request }) => {
  const response = await request.get("/api/metrolist");
  expect(response.ok()).toBeTruthy();
  const { items } = await response.json();
  await page.goto("/rentals");
  const rows = page.getByRole("main").getByRole("article");
  if (!items.length) {
    await expect(rows).toHaveCount(0);
    await expect(page.getByText("No current Metrolist applications match a RentSay address.")).toBeVisible();
    return;
  }
  const first = items[0];
  const application: MetrolistOpportunity = first.metrolist_opportunities[0];
  const address = page.locator('a[href="/properties/' + first.id + '"]');
  const row = rows.filter({ has: address });
  await expect(address).toHaveText(first.address);
  const source = new URL(application.url);
  expect(source.origin).toBe("https://www.boston.gov");
  await expect(row.getByRole("link", { name: "View on Boston Metrolist" }).first())
    .toHaveAttribute("href", source.href);
  const price = application.units.find(unit => unit.monthly_usd_cents)?.monthly_usd_cents;
  if (price) {
    const rent = "$" + (price / 100).toLocaleString("en-US") + " / month";
    await expect(row).toContainText(rent);
  }
  await address.click();
  await expect(page.locator("#rentals")).toContainText("View on Boston Metrolist");
});

test("USDA reports link the same property and vacancy count from the directory", async ({ page, request }) => {
  const response = await request.get("/api/usda-projects?limit=24");
  expect(response.ok()).toBeTruthy();
  const { items, next_cursor } = await response.json();
  expect(items.length).toBeGreaterThan(0);
  const first = items[0];
  const project: RuralProject = first.usda_projects.find((p: RuralProject) => (p.vacant_units ?? 0) > 0);
  const count = project.vacant_units + " of " + project.total_units + " units reported vacant";
  await page.goto("/rentals?source=usda");
  const address = page.locator('a[href="/properties/' + first.id + '"]');
  await expect(address).toHaveText(first.address);
  await expect(page.getByRole("article").filter({ has: address })).toContainText(count);
  if (next_cursor) {
    await expect(page.getByRole("link", { name: "More vacancy reports" }))
      .toHaveAttribute("href", "/rentals?source=usda&cursor=" + next_cursor);
  }
  await address.click();
  await expect(page.locator("#rentals")).toContainText(count);
});
