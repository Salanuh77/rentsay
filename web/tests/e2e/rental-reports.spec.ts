import { expect, test } from "@playwright/test";

test("the landlord links each rental report to the matching property", async ({ page }) => {
  await page.goto("/landlords/61");
  const section = page.getByRole("region", { name: "Rental information" });
  await expect(section).toContainText("2 of 18 units reported vacant");
  await expect(section).toContainText("$1,125 / month");
  await expect(page.getByText("No current listings are indexed here.")).toHaveCount(0);
  await section.getByRole("link", { name: "25 Sample Street" }).click();
  await expect(page).toHaveURL(/properties\/61#rentals$/);
  await expect(page.locator("#rentals")).toContainText("$1,125 / month");
});

test("renters can distinguish Boston applications, lotteries and waitlists", async ({ page }) => {
  await page.goto("/discover");
  await page.getByRole("link", { name: "Rental openings and waitlists" }).click();
  const rows = page.getByRole("article").filter({ hasText: "25 Sample Street" });
  await expect(rows).toHaveCount(3);
  await expect(rows).toContainText([
    "Studio · $1,125 / month · 60% of area median income",
    "Waitlist",
    "Rental lottery · Apply by Mar 1, 2099",
  ]);
  await rows.first().getByRole("link", { name: "25 Sample Street" }).click();
  const details = page.locator("#rentals");
  await expect(details).toContainText("First come, first served");
  await expect(details.getByRole("link", { name: "View on Boston Metrolist" }).first())
    .toHaveAttribute("href", "https://www.boston.gov/metrolist/first");
  await expect(page.getByRole("heading", { name: "Current rental listings" })).toHaveCount(0);
});

test("New York applications link to the matching property, manager and publisher", async ({ page }) => {
  await page.goto("/discover");
  await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Rentals" }).click();
  await expect(page.getByRole("heading", {name: "Rental listings", level: 1})).toBeVisible();
  await page.getByRole("combobox", { name: "State", exact: true }).selectOption("NY");
  await page.getByLabel("City or town").fill("alb");
  await page.getByLabel("Listing type").selectOption("lottery");
  await page.getByRole("button", { name: "Show rentals" }).click();
  await expect(page.getByRole("status")).toContainText("1 listing");
  const result = page.getByRole("article");
  await expect(result).toContainText("1 bed · $987 / month · 55% of area median income");
  await expect(result).toContainText("Apply by Jan 23, 2099");
  await expect(result.getByRole("link", { name: "View on New York Housing" })).toHaveAttribute("href", "https://example.test/ny/1");
  await result.getByRole("link", { name: "Sample Homes" }).click();
  await expect(page.locator("#rentals")).toContainText("$987 / month");
  await page.goBack();
  await expect(page.getByLabel("City or town")).toHaveValue("alb");
  await result.getByRole("link", { name: "14 Hudson Way" }).click();
  await expect(page.locator("#rentals")).toContainText("View on New York Housing");
});

test("advertised rentals link to the manager and property without implying an application deadline or ownership", async ({ page }) => {
  await page.goto("/rentals");
  await page.getByLabel("Listing type").selectOption({ label: "Advertised rentals" });
  await page.getByRole("button", { name: "Show rentals" }).click();
  await expect(page).toHaveURL(/kind=advertised/);
  await expect(page.getByRole("status")).toHaveText("1 listing");
  const row = page.getByRole("article");
  await expect(row).toContainText("Advertised rental");
  await expect(row).not.toContainText(/expires|Invalid Date/i);
  await expect(row).toContainText("Unit 14 · Studio · 1 bath · $1,200.50 / month");
  await expect(row).not.toContainText(/Apply by|income restrictions|Income limits/);
  await expect(row.locator('a[href^="/landlords/"]')).toHaveCount(0);
  const url = "https://listing.example.test/unit/14";
  await expect(row.getByRole("link", { name: "View listing from Fixture licensed partner" })).toHaveAttribute("href", url);
  await expect(row.getByRole("link", { name: "Source terms" })).toHaveAttribute("href", "https://listing.example.test/terms");
  await row.getByRole("link", { name: "12 Test Lane" }).click();
  await expect(page).toHaveURL(/properties\/41$/);
  await expect(page.getByRole("region", { name: "Authorized listings" }).getByRole("link", { name: "12 Test Lane" })).toHaveAttribute("href", url);
  await page.goBack();
  await expect(page.getByLabel("Listing type")).toHaveValue("advertised");
  await page.getByRole("combobox", { name: "State", exact: true }).selectOption("MA");
  await page.getByRole("button", { name: "Show rentals" }).click();
  await expect(page.getByRole("status")).toHaveText("No listings match these filters.");
  await expect(page.getByRole("article")).toHaveCount(0);
});

test("unmatched statewide applications go directly to the source", async ({ page }) => {
  await page.goto("/rentals?state=MA&city=Greenfield");
  const result = page.getByRole("article");
  await expect(result).toContainText("No income restrictions");
  await expect(result).toContainText("$1,475 / month");
  await expect(result.getByRole("link", {name: "52 Valley Road"})).toHaveAttribute("href", "https://example.test/ma/4");
  await expect(result.locator('a[href^="/"]')).toHaveCount(0);
});

test("filters survive pagination and reset cleanly on a narrow phone", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 750 });
  await page.goto("/rentals?state=NY&city=buff&kind=waitlist");
  await expect(page.getByRole("status")).toContainText("1–24 of 25 listings");
  await expect(page.getByRole("article")).toHaveCount(24);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  await page.getByRole("link", { name: "Next listings" }).click();
  await expect(page).toHaveURL(/state=NY&city=buff&kind=waitlist&offset=24/);
  await expect(page.getByRole("article")).toContainText("25 Canal Street");
  await expect(page.getByRole("link", { name: "Previous" })).toHaveAttribute("href", "/rentals?state=NY&city=buff&kind=waitlist");
  await page.getByLabel("City or town").fill("No such city");
  await page.getByRole("button", { name: "Show rentals" }).click();
  await expect(page.getByRole("status")).toContainText("No listings match");
  await expect(page).not.toHaveURL(/offset=/);
  await page.getByRole("link", { name: "Clear filters" }).click();
  await expect(page.getByLabel("City or town")).toHaveValue("");
  await expect(page.getByRole("article")).toHaveCount(24);
});

test("rural reports preserve the vacancy date and the full building mix", async ({ page }) => {
  await page.goto("/rentals");
  await page.getByRole("link", { name: "Rural housing" }).click();
  await expect(page.getByRole("button", { name: "Show reports" })).toBeVisible();
  await page.getByRole("combobox", { name: "State", exact: true }).selectOption("MA");
  await page.getByRole("button", { name: "Show reports" }).click();
  await expect(page).toHaveURL(/source=usda&state=MA/);
  await page.getByRole("link", { name: "33 Rural Lane" }).click();
  const report = page.locator("#rentals");
  await expect(report).toContainText("2 of 18 units reported vacant on Nov 17, 2026");
  await expect(report).toContainText("12 × 1 bed · 6 × 2 bed");
  await page.goto("/rentals?source=usda&state=AK");
  await expect(page.getByText("No reported vacancies match this search.")).toBeVisible();
  await expect(page.getByRole("article")).toHaveCount(0);
});
