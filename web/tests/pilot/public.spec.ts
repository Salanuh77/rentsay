import { expect, test } from "@playwright/test";
import type { PropertyAddress, PropertyPhoto } from "../../lib/models";

test.beforeEach(async ({ context }) => {
  await context.route("**/*", async (route) => {
    if (["GET", "HEAD", "OPTIONS"].includes(route.request().method())) {
      return route.continue();
    }
    await route.abort("blockedbyclient");
    throw new Error(
      "The read-only pilot attempted " + route.request().method(),
    );
  });
});

test("a renter can open a live directory result and return to the list", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page).toHaveURL(/\/discover$/);
  await expect(
    page.getByRole("heading", {
      name: "Find a landlord or building",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.locator("#directory-results article").first(),
  ).toBeVisible();
  await page.getByRole("link", { name: "Landlord name", exact: true }).click();
  const result = page.locator(".resultCard").first();
  const name = await result.getByRole("heading").innerText();
  await result.click();
  await expect(
    page.getByRole("heading", {
      name: new RegExp(
        "^" + name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + "$",
        "i",
      ),
      level: 1,
    }),
  ).toBeVisible();
  await page
    .locator("main")
    .getByRole("link", { name: "Landlord directory", exact: true })
    .click();
  await expect(page.locator(".resultCard").first()).toBeVisible();
});

test("a public portfolio property links back to its landlord and cites relationship evidence", async ({
  page,
  request,
}) => {
  const results = await request.get("/api/landlords?limit=32");
  expect(results.ok()).toBeTruthy();
  const directory: { items: { id: number; property_count: number }[] } =
    await results.json();
  const owner = directory.items.find((item) => item.property_count > 0);
  expect(
    owner,
    "Pilot needs a public landlord with at least one indexed property",
  ).toBeDefined();
  const profile = await request.get("/api/landlords/" + owner!.id);
  expect(profile.ok()).toBeTruthy();
  const data: {
    name: string;
    properties: { id: number; address: string; source_url: string }[];
  } = await profile.json();
  const property = data.properties.find((item) => !!item.source_url);
  expect(
    property,
    "Portfolio needs a relationship with a public source",
  ).toBeDefined();
  await page.goto("/landlords/" + owner!.id);
  await page
    .locator('#portfolio a[href="/properties/' + property!.id + '"]')
    .first()
    .click();
  await expect(
    page.getByRole("heading", {
      name: property!.address,
      level: 1,
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Property ratings", exact: true }),
  ).toBeVisible();
  const relationship = page
    .locator(".propertyRelation")
    .filter({ has: page.getByRole("link", { name: data.name, exact: true }) });
  const source = property!.source_url.replace(
    /^\/api(\/submissions\/\d+)$/,
    "$1",
  );
  const evidence = relationship
    .locator('a[target="_blank"]')
    .filter({ visible: true });
  await expect
    .poll(() =>
      evidence.evaluateAll((links) =>
        links.map((link) => (link as HTMLAnchorElement).href),
      ),
    )
    .toContain(new URL(source, page.url()).href);
});

test("a signed-out contribution opens account sign-in with its intended action", async ({
  page,
}) => {
  await page.goto("/contribute?mode=property");
  await expect(
    page.getByRole("heading", { name: "Add a landlord or property", level: 1 }),
  ).toBeVisible();
  await expect(
    page.getByRole("combobox", { name: "What are you adding?" }),
  ).toHaveValue("property");
  await expect(
    page.getByRole("button", { name: "Submit for review" }),
  ).toHaveCount(0);
  await page.getByRole("link", { name: "Sign in to contribute" }).click();
  await expect(page.getByLabel("Public alias")).toBeVisible();
  await expect(page.getByLabel("Password", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Sign in", exact: true }),
  ).toBeVisible();
  expect(new URL(page.url()).searchParams.get("next")).toBe(
    "/contribute?mode=property",
  );
});

test("Discover opens a photographed rental with visible address, credit and license", async ({
  page,
  request,
}) => {
  const sample = await request.get("/api/properties?has_photo=1&limit=1");
  expect(sample.ok()).toBeTruthy();
  const data: { items: PropertyAddress[] } = await sample.json();
  const property = data.items[0];
  expect(
    property,
    "Pilot must contain a verified and licensed property photograph",
  ).toBeDefined();
  const photo: PropertyPhoto | undefined = property.photos?.[0];
  expect(
    photo,
    "Photographed search returned a property without an image",
  ).toBeDefined();
  await page.goto("/");
  await page
    .getByRole("link", { name: "Browse properties with photos" })
    .click();
  await expect(
    page.getByRole("heading", { name: "Properties with photos", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("link", {
      name: "View property at " + property.address,
      exact: true,
    })
    .first()
    .click();
  await expect(
    page.getByRole("heading", {
      name: property.address,
      exact: true,
      level: 1,
    }),
  ).toBeVisible();
  const gallery = page.getByRole("region", { name: "Property photos" });
  const image = gallery
    .getByRole("img", {
      name: photo!.caption || "Photograph of " + property.address,
      exact: true,
    })
    .first();
  await image.scrollIntoViewIfNeeded();
  await expect
    .poll(() =>
      image.evaluate(
        (el: HTMLImageElement) => el.complete && el.naturalWidth > 1,
      ),
    )
    .toBeTruthy();
  await expect(
    gallery
      .getByRole("link", {
        name: "Photo source and credit: " + photo!.attribution,
        exact: true,
      })
      .first(),
  ).toHaveAttribute("href", photo!.source_url);
  await expect(
    gallery
      .getByRole("link", {
        name: "Photo license: " + photo!.license,
        exact: true,
      })
      .first(),
  ).toHaveAttribute("href", photo!.license_url);
});

test("local businesses can reach the sponsorship inquiry without signing in", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .getByRole("contentinfo")
    .getByRole("link", { name: "Advertise with RentSay" })
    .click();
  await expect(
    page.getByRole("heading", { name: "Advertise with RentSay", level: 1 }),
  ).toBeVisible();
  await expect(
    page.getByRole("textbox", { name: "Business email" }),
  ).toBeVisible();
  await expect(
    page.getByRole("combobox", { name: "Desired state" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Send inquiry" }),
  ).toBeEnabled();
});

test("renters can choose a landlord type from the default landlord directory", async ({
  page,
}) => {
  await page.goto("/");
  const kinds = page.locator(".resultCard .resultDetails > small");
  await expect(kinds.first()).toHaveText("Individual landlord");
  const nav = page.getByRole("navigation", { name: "Landlord type" });
  await nav.getByRole("link", { name: "Companies", exact: true }).click();
  await expect(kinds.first()).toHaveText(
    /Corporation|Limited liability company|Property management company/,
  );
  await nav.getByRole("link", { name: "Housing authorities" }).click();
  await expect(kinds.first()).toHaveText("Public housing authority");
  await nav.getByRole("link", { name: "Individual landlords" }).click();
  await expect(kinds.first()).toHaveText("Individual landlord");
});
