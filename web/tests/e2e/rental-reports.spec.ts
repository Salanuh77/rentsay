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
  const row = page.getByRole("article").filter({ hasText: "25 Sample Street" });
  await expect(row).toContainText("Studio · $1,125 / month · 60% of area median income");
  await expect(row).toContainText("Waitlist");
  await expect(row).toContainText("Rental lottery · Apply by Mar 1, 2099");
  await row.getByRole("link", { name: "25 Sample Street" }).click();
  const details = page.locator("#rentals");
  await expect(details).toContainText("First come, first served");
  await expect(details.getByRole("link", { name: "View on Boston Metrolist" }).first())
    .toHaveAttribute("href", "https://www.boston.gov/metrolist/first");
  await expect(page.getByRole("heading", { name: "Current rental listings" })).toHaveCount(0);
});

test("rural reports preserve the vacancy date and the full building mix", async ({ page }) => {
  await page.goto("/rentals");
  await page.getByRole("link", { name: "Rural housing" }).click();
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
