import { test, expect } from "@playwright/test";
test("tenant finds a documented manager through an address", async ({
  page,
}) => {
  await page.goto("/");
  await page.evaluate(() => document.fonts.ready);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await expect(
    page.getByRole("heading", { name: "Find a landlord or building" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Landlord name", exact: true }).click();
  await page
    .getByRole("combobox", { name: /Search by landlord/ })
    .fill("12 Test Lane");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await page.getByRole("link", { name: /Fixture Housing Cooperative/ }).click();
  await expect(
    page.getByRole("heading", { name: "Fixture Housing Cooperative" }),
  ).toBeVisible();
  await expect(
    page.getByText("Manager (Documented) · Historical relationship"),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Test rental register" }),
  ).toHaveAttribute("href", "https://example.test/source");
  await expect(
    page.getByText("Landlord response", { exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});
test("tenant signs in and sends a review with private dates and category scores", async ({
  page,
}) => {
  await page.goto("/landlords/7/review");
  await page
    .getByRole("link", { name: "Sign in or create an account" })
    .click();
  await page.getByLabel("Public alias").fill("fixture_renter");
  await page.getByLabel("Password", { exact: true }).fill("testpassword1234");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByRole("radio", { name: "4 out of 5" }).check();
  await page.getByLabel("Rental property (optional)").selectOption("41");
  await page.getByLabel("Start month").fill("2023-01");
  await page.getByLabel("End or latest month").fill("2024-02");
  await page
    .getByLabel("Your experience")
    .fill("The manager answered repair requests within two business days.");
  await page.getByLabel("Would you rent from them again?").selectOption("yes");
  await page.getByText("Category ratings (optional)").click();
  await page
    .getByRole("combobox", { name: "Communication", exact: true })
    .selectOption("5");
  await page.getByRole("button", { name: "Submit for moderation" }).click();
  await expect(
    page.getByRole("heading", { name: "Review submitted" }),
  ).toBeVisible();
});
test("all states and missing coverage are navigable without map interaction", async ({
  page,
}) => {
  await page.goto("/coverage");
  await expect(
    page.getByRole("link", { name: "Hawaii", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "New York", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Landlords with rentals in New York" }),
  ).toBeVisible();
  await page.goto("/discover?q=no-match");
  await expect(
    page.getByRole("heading", { name: "No matching profiles" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Request a profile" }).first().click();
  await expect(
    page.getByRole("heading", { name: "Request a profile" }),
  ).toBeVisible();
});
