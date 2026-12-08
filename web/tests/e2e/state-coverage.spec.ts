import { expect, test } from "@playwright/test";

test("state coverage links directory feeds and sources under review", async ({ page }) => {
  await page.goto("/coverage");
  await page.getByRole("link", { name: "New York data sources" }).click();
  await expect(page.getByRole("heading", { name: "New York data sources" })).toBeVisible();
  const feed = page.getByRole("row", { name: /Fixture rental register/ });
  await expect(feed.getByRole("cell", { name: "18", exact: true })).toBeVisible();
  await expect(feed.getByRole("cell", { name: "Jan 1, 2024" })).toBeVisible();
  const source = page.getByRole("listitem").filter({ has: page.getByRole("heading", { name: "Test County" }) });
  await expect(source.getByRole("link", { name: "Parcel boundaries" })).toHaveAttribute("href", "https://example.test/parcels");
  await expect(source.getByText(/Pending publisher terms review/)).toBeVisible();
  await expect(source.getByRole("link", { name: "Publisher terms" })).toHaveAttribute("href", "https://example.test/terms");
  await expect(page.getByRole("link", { name: /Find landlords in New York/ })).toHaveAttribute("href", "/discover?state=NY&search=landlord");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
