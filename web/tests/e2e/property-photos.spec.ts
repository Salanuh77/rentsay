import { expect, test } from "@playwright/test";

test("default results keep named individuals ahead of companies and housing authorities", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page.locator(".resultCard h3")).toHaveText([
    "Zoe Fixture",
    "Fixture Housing Cooperative",
    "Area Fixture Housing Authority",
  ]);
  await expect(page.locator(".resultCard .resultDetails > small")).toHaveText([
    "Named individual",
    "Corporation",
    "Public housing authority",
  ]);
});

test("the root preserves filters and opens Discover without an onboarding screen", async ({
  page,
}) => {
  await page.goto("/?q=Fixture&state=NY");
  await expect(page).toHaveURL(/\/discover\?q=Fixture&state=NY$/);
  await expect(
    page.getByRole("heading", {
      name: "Know who you’re renting from.",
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
  await expect(page.locator(".discoveryPhoto")).toContainText("Test City, NY");
  await page.goto("/discover?state=CA");
  await expect(page.locator(".discoveryPhoto")).toHaveCount(0);
  await expect(
    page.getByRole("link", { name: "Browse properties with photos" }),
  ).toHaveAttribute("href", "/properties?state=CA&has_photo=1");
});
