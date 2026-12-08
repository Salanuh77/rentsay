import { expect, test } from "@playwright/test";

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
  await page.goto("/discover");
  await expect(
    page.getByRole("heading", { name: "Discover landlords", exact: true }),
  ).toBeVisible();
  const result = page.locator(".resultCard").first();
  const name = await result.getByRole("heading").innerText();
  await result.click();
  await expect(
    page.getByRole("heading", { name, exact: true, level: 1 }),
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
