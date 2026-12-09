import { expect, test } from "@playwright/test";
import type { RentalOpportunity, RuralProject } from "../../lib/models";

for (const state of ["MA", "NY"]) {
  test(state + " listings match publisher records and link verified addresses", async ({ page, request }) => {
    const response = await request.get("/api/rentals", { params: { state, limit: 24, offset: 0 } });
    expect(response.ok()).toBeTruthy();
    const { items, total } = await response.json() as { items: RentalOpportunity[]; total: number };
    await page.goto("/rentals?state=" + state);
    const rows = page.getByRole("main").getByRole("article");
    await expect(rows).toHaveCount(items.length);
    await expect(page.getByRole("combobox", { name: "State", exact: true })).toHaveValue(state);
    if (!items.length) {
      expect(total).toBe(0);
      await expect(page.getByRole("status")).toContainText("No listings match");
      return;
    }
    expect(total).toBeGreaterThanOrEqual(items.length);
    for (const [index, item] of items.entries()) {
      expect(item.state).toBe(state);
      const row = rows.nth(index);
      const destination = new URL(item.url);
      expect(destination.protocol).toBe("https:");
      const prefix = item.kind === "advertised" ? "View listing from " : "View on ";
      const publisher = row.getByRole("link", { name: prefix + item.source_title, exact: true });
      await expect(publisher).toHaveAttribute("href", destination.href);
      if (item.address) await expect(row.getByRole("heading")).toContainText(item.address);
      if (!item.property_id) {
        await expect(row.locator('a[href^="/"]')).toHaveCount(0);
        continue;
      }
      await expect(row.getByRole("heading").getByRole("link")).toHaveAttribute("href", "/properties/" + item.property_id);
      const owner = item.landlords?.[0];
      if (owner) await expect(row.locator('a[href="/landlords/' + owner.id + '"]').first()).toHaveText(owner.name);
    }
    const priced = items.findIndex(item => (item.units?.[0]?.monthly_usd_cents ?? 0) > 0);
    if (priced >= 0) {
      const cents = items[priced].units[0].monthly_usd_cents!;
      const rent = (cents / 100).toLocaleString("en-US", {
        style: "currency", currency: "USD", minimumFractionDigits: cents % 100 ? 2 : 0,
      }) + " / month";
      await expect(rows.nth(priced)).toContainText(rent);
    }
    const match = items.findIndex(item => item.property_id);
    if (match >= 0) {
      await rows.nth(match).getByRole("heading").getByRole("link").click();
      if (items[match].kind === "advertised") {
        const listings = page.getByRole("region", { name: "Authorized listings" });
        await expect(listings).toBeVisible();
        expect(await listings.getByRole("link").evaluateAll(links => links.map(link => link.getAttribute("href"))))
          .toContain(items[match].url);
      } else {
        await expect(page.locator("#rentals").getByRole("link", {
          name: "View on " + items[match].source_title,
        }).first()).toBeVisible();
      }
    }
  });
}

test("the advertised filter displays only published manager listings and allows an empty inventory", async ({ page, request }) => {
  const response = await request.get("/api/rentals?kind=advertised&limit=24&offset=0");
  expect(response.ok()).toBeTruthy();
  const { items, total } = await response.json() as { items: RentalOpportunity[]; total: number };
  await page.goto("/rentals?kind=advertised");
  await expect(page.getByLabel("Listing type")).toHaveValue("advertised");
  const rows = page.getByRole("main").getByRole("article");
  await expect(rows).toHaveCount(items.length);
  if (!items.length) {
    expect(total).toBe(0);
    await expect(page.getByRole("status")).toContainText("No listings match");
  }
  for (const [index, item] of items.entries()) {
    expect(item.kind).toBe("advertised");
    expect(["MA", "NY"]).toContain(item.state);
    const row = rows.nth(index);
    await expect(row).not.toContainText("Apply by");
    await expect(row.getByRole("link", { name: "View listing from " + item.source_title, exact: true }))
      .toHaveAttribute("href", new URL(item.url).href);
  }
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
