import { expect, test } from "@playwright/test";

test("a renter goes from national coverage to statewide and local rental programs", async ({ page }) => {
  await page.goto("/coverage");
  const index = page.getByRole("region", { name: "Rental openings and waitlists" });
  await index.getByRole("link", { name: "Massachusetts" }).click();
  await expect(page).toHaveURL(/\/coverage\/MA#rental-openings$/);
  const programs = page.getByRole("region", { name: "Rental openings and waitlists" });
  const program = programs.getByRole("listitem").filter({ hasText: "Boston Metrolist" });
  await expect(program.getByText("Greater Boston", { exact: true })).toBeVisible();
  await expect(program.getByRole("link")).toHaveAttribute("href", "https://www.boston.gov/metrolist/search");
  await expect(programs.getByRole("link", { name: "CHAMP" })).toHaveAttribute("href", "https://housingapplication.mass.gov/");
  await expect(programs.getByRole("link")).toHaveCount(3);
  await page.goto("/coverage/ny");
  const city = programs.getByRole("listitem").filter({ hasText: "NYC Housing Connect" });
  await expect(city.getByText("New York City’s five boroughs", { exact: true })).toBeVisible();
  await expect(city.getByRole("link")).toHaveAttribute("href", "https://housingconnect.nyc.gov/PublicWeb/");
  await expect(programs.getByRole("link", { name: /New York State/ })).toHaveAttribute("href", "https://hcr.ny.gov/lotteries");
});

test("a state without a curated program shows no application links for other states", async ({ page }) => {
  await page.goto("/coverage/AK");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Alaska");
  await expect(page.getByRole("region", { name: "Rental openings and waitlists" })).toHaveCount(0);
});
