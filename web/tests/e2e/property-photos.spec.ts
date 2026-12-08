import { expect, test } from "@playwright/test";

test("Discover shows landlords first with contextual rental locations and an exact-address photograph", async ({
  page,
}) => {
  await page.goto("/");
  await expect(
    page.getByRole("link", { name: "View property at 12 Test Lane" }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: /Zoe Fixture/ })).toContainText(
    "Rental in Test City, NY",
  );
  await expect(
    page.getByRole("link", {
      name: "View landlord photo album for 12 Test Lane",
    }),
  ).toHaveCount(0);
  await expect(page.locator(".resultCard h3")).toHaveText([
    "Zoe Fixture",
    "Fixture Housing Cooperative",
    "Area Fixture Housing Authority",
  ]);
  await expect(page.locator(".resultCard .resultDetails > small")).toHaveText([
    "Individual landlord",
    "Corporation",
    "Public housing authority",
  ]);
});

test("a renter can browse just the landlords with published property albums", async ({
  page,
}) => {
  await page.goto("/discover");
  await page
    .getByRole("link", { name: "Landlords with photo albums", exact: true })
    .click();
  await expect(page).toHaveURL(/has_photo=1/);
  const entry = page
    .getByRole("article")
    .filter({
      has: page.getByRole("heading", { name: "Fixture Housing Cooperative" }),
    });
  await expect(
    entry.getByRole("img", {
      name: "Test façade photographed at 43 Rainier Street",
    }),
  ).toBeVisible();
  await expect(
    entry.getByRole("link", {
      name: "View photo album for Fixture Housing Cooperative",
    }),
  ).toHaveAttribute("href", "/landlords/7/photos");
  await page.getByRole("link", { name: "Show all landlords" }).click();
  await expect(page.locator(".resultCard h3").first()).toHaveText(
    "Zoe Fixture",
  );
});

test("the root preserves filters and opens Discover without an onboarding screen", async ({
  page,
}) => {
  await page.goto("/?q=Fixture&state=NY");
  await expect(page).toHaveURL(/\/discover\?q=Fixture&state=NY$/);
  await expect(
    page.getByRole("heading", {
      name: "Find a landlord or building",
      exact: true,
    }),
  ).toBeVisible();
  await page.getByRole("link", { name: /Fixture Housing Cooperative/ }).click();
  await page
    .getByRole("link", { name: "Landlord directory", exact: true })
    .click();
  await expect(
    page.getByRole("combobox", { name: "State", exact: true }),
  ).toHaveValue("NY");
});

test("photographed properties are discoverable with source and license on their address and portfolio", async ({
  page,
}) => {
  await page.goto("/");
  const alt = "Test façade photographed at 12 Test Lane";
  const photo = page.getByRole("img", { name: alt });
  await expect(photo).toBeVisible();
  await expect
    .poll(() => photo.evaluate((img: HTMLImageElement) => img.naturalWidth))
    .toBeGreaterThan(0);
  await page
    .getByRole("link", { name: "Browse properties with photos" })
    .click();
  await expect(
    page.getByRole("heading", { name: "Properties with photos" }),
  ).toBeVisible();
  await expect(
    page.getByRole("checkbox", { name: "Only properties with photos" }),
  ).toBeChecked();
  await page
    .getByRole("link", { name: "View property at 12 Test Lane" })
    .click();
  await expect(photo).toBeVisible();
  await expect(
    page.getByRole("link", {
      name: "Photo source and credit: Fixture photographer",
    }),
  ).toHaveAttribute("href", "https://example.test/photographs/41");
  await expect(
    page.getByRole("link", { name: "Photo license: CC BY 4.0" }),
  ).toHaveAttribute("href", "https://creativecommons.org/licenses/by/4.0/");
  await expect(
    page.getByRole("link", { name: "Address evidence" }),
  ).toHaveAttribute("href", "https://example.test/address-evidence/41");
  await page
    .getByRole("link", { name: "Fixture Housing Cooperative", exact: true })
    .click();
  await expect(
    page
      .getByRole("region", { name: "Portfolio photos", exact: true })
      .getByRole("img", { name: alt }),
  ).toBeVisible();
  await page.goto("/properties/42");
  await expect(
    page.getByRole("heading", { name: "Property photos" }),
  ).toHaveCount(0);
});

test("unavailable publisher media retains attribution and leaves the address usable", async ({
  page,
}) => {
  await page.route("**/api/property-photos/41/fixture", (route) =>
    route.abort("failed"),
  );
  await page.goto("/properties/41");
  await expect(page.getByText("Photograph unavailable")).toBeVisible();
  await expect(
    page.getByRole("link", {
      name: "Photo source and credit: Fixture photographer",
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "12 Test Lane", level: 1 }),
  ).toBeVisible();
});

test("state discovery features a photograph from the selected state", async ({
  page,
}) => {
  await page.goto("/discover?state=NY");
  await expect(
    page.getByRole("complementary", { name: "Photographed rental property" }),
  ).toContainText("Test City, NY");
  await page.goto("/discover?state=CA");
  await expect(
    page.getByRole("complementary", { name: "Photographed rental property" }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("link", { name: "Browse properties with photos" }),
  ).toHaveAttribute("href", "/properties?state=CA&has_photo=1");
});

test("a building card links to its documented landlord's photo album without publishing a roster", async ({
  page,
}) => {
  await page.goto("/discover?state=WA&search=address");
  const card = page
    .getByRole("article")
    .filter({ hasText: "43 Rainier Street" });
  await expect(
    card.getByRole("img", {
      name: "Test façade photographed at 43 Rainier Street",
    }),
  ).toBeVisible();
  await expect(
    card.getByRole("link", {
      name: "View landlord photo album for 43 Rainier Street",
    }),
  ).toHaveAttribute("href", "/landlords/7/photos");
  await expect(card).not.toContainText("Fixture Housing Cooperative");
});
