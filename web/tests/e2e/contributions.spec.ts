import { test, expect, type Page } from "@playwright/test";
async function signedIn(page: Page) {
  await page
    .context()
    .addCookies([
      { name: "fixture_auth", value: "1", url: "http://127.0.0.1:4311" },
    ]);
}
async function newProperty(page: Page) {
  await page.getByLabel("Rental street address").fill("321 Sample Street");
  await page.getByLabel("City", { exact: true }).fill("Test City");
  await page
    .getByRole("combobox", { name: "State", exact: true })
    .selectOption("NY");
  await page.getByLabel("ZIP code").fill("12345");
}
async function newLandlord(page: Page) {
  await page.getByLabel("Public landlord name").fill("Sample Manager LLC");
  await page.getByLabel("Landlord type").selectOption("LLC");
}
async function send(page: Page) {
  const request = page.waitForRequest(
    (r) => r.url().endsWith("/api/submissions") && r.method() === "POST",
  );
  await page.getByRole("button", { name: "Submit for review" }).click();
  await expect(
    page.getByRole("heading", { name: "Submission pending review" }),
  ).toBeVisible();
  return (await request).postDataJSON();
}

test("signed-out renter can discover contribution and preserve an existing landlord through sign-in", async ({
  page,
}) => {
  await page.goto("/");
  await expect(
    page.getByRole("link", { name: "Add a landlord or property" }).first(),
  ).toBeVisible();
  await page.goto("/landlords/7");
  await page.getByRole("link", { name: "Suggest a rental property" }).click();
  await page.getByRole("link", { name: "Sign in to contribute" }).click();
  await page.getByLabel("Public alias").fill("fixture_renter");
  await page.getByLabel("Password", { exact: true }).fill("testpassword1234");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(
    page.getByText("Fixture Housing Cooperative", { exact: true }),
  ).toBeVisible();
  await newProperty(page);
  await page.getByLabel("Role at this rental").selectOption("manager");
  await page
    .getByLabel("Public source URL (optional)")
    .fill("https://example.test/public");
  const body = await send(page);
  expect(body).toMatchObject({
    landlord_id: 7,
    address: "321 Sample Street",
    role: "manager",
    source_url: "https://example.test/public",
  });
  expect(body).not.toHaveProperty("name");
});

test("typed address claims do not invent a landlord", async ({ page }) => {
  await signedIn(page);
  await page.goto("/contribute?mode=property");
  await newProperty(page);
  await expect(page.getByLabel("Role at this rental")).toHaveCount(0);
  const body = await send(page);
  expect(body).toMatchObject({
    address: "321 Sample Street",
    city: "Test City",
    state: "NY",
    zip: "12345",
  });
  expect(body).not.toHaveProperty("role");
  expect(body).not.toHaveProperty("landlord_id");
});

test("approved community relationships show their provenance and open the correct property review", async ({
  page,
}) => {
  await signedIn(page);
  await page.goto("/properties/42");
  const proof = page.getByRole("link", { name: "Community submission" });
  await expect(proof).toHaveAttribute("href", "/submissions/73");
  await page.goto("/submissions/73");
  await expect(
    page.getByRole("heading", { name: "Community contribution" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "View rental property" }).click();
  await page.getByRole("link", { name: "Review this rental" }).click();
  await expect(page.getByLabel("Rental property (optional)")).toHaveValue("42");
});

test("signed-in renter checks duplicates and adds a landlord at an existing property", async ({
  page,
}) => {
  await signedIn(page);
  await page.goto("/contribute?mode=add-landlord");
  await newLandlord(page);
  await expect(
    page.getByRole("link", { name: /Fixture Housing Cooperative/ }),
  ).toBeVisible();
  await page.getByLabel("Find an existing property").fill("12 Test");
  await page.getByRole("button", { name: /12 Test Lane/ }).click();
  await page.getByLabel("Role at this rental").selectOption("landlord");
  const body = await send(page);
  expect(body).toMatchObject({
    name: "Sample Manager LLC",
    kind: "LLC",
    property_id: 41,
    role: "landlord",
  });
  expect(body).not.toHaveProperty("address");
});

test("renter finds the rental from its portfolio, sees per-category count, and retains property context when signing in", async ({
  page,
}) => {
  await page.goto("/landlords/7");
  await page
    .locator("#portfolio")
    .getByRole("link", { name: "12 Test Lane", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "12 Test Lane" }),
  ).toBeVisible();
  await expect(page.locator(".propertyScoreGrid")).toContainText("4.5");
  await expect(page.locator(".propertyScoreGrid")).toContainText("2 ratings");
  await page.getByRole("link", { name: "Review this rental" }).click();
  await page
    .getByRole("link", { name: "Sign in or create an account" })
    .click();
  await page.getByLabel("Public alias").fill("fixture_renter");
  await page.getByLabel("Password", { exact: true }).fill("testpassword1234");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByLabel("Rental property (optional)")).toHaveValue("41");
  await page.getByText("Property ratings (optional)").click();
  await page
    .getByRole("combobox", { name: "Noise levels", exact: true })
    .selectOption("4");
  await page.getByLabel("Rental property (optional)").selectOption("");
  await expect(page.getByText("Property ratings (optional)")).toHaveCount(0);
  await page.getByLabel("Rental property (optional)").selectOption("41");
  await page.getByText("Property ratings (optional)").click();
  await expect(
    page.getByRole("combobox", { name: "Noise levels", exact: true }),
  ).toHaveValue("");
});
