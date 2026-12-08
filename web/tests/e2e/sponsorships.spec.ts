import { expect, test } from "@playwright/test";

test("a business can inquire without signing in and retain its details during a failed attempt", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Advertise with RentSay" }).click();
  await page.getByLabel("Business name").fill("Fixture Plumbing");
  await page.getByLabel("Business email").fill("business@example.test");
  await page.getByLabel("Desired city").fill("Test City");
  await page
    .getByRole("combobox", { name: "Desired state" })
    .selectOption("NY");
  await page
    .getByLabel("Business website (optional)")
    .fill("https://example.test/");
  await page
    .getByLabel("Note for our team (optional)")
    .fill("Please provide information about this city.");
  const endpoint = "**/api/sponsorship-inquiries";
  await page.route(endpoint, (route) =>
    route.fulfill({ status: 503, json: { error: "Temporarily unavailable." } }),
  );
  await page.getByRole("button", { name: "Send inquiry" }).click();
  await expect(page.locator("form").getByRole("alert")).toContainText(
    "Temporarily unavailable",
  );
  await expect(page.getByLabel("Business email")).toHaveValue(
    "business@example.test",
  );
  await page.unroute(endpoint);
  const sent = page.waitForRequest(
    (req) =>
      req.method() === "POST" &&
      req.url().endsWith("/api/sponsorship-inquiries"),
  );
  await page.getByRole("button", { name: "Send inquiry" }).click();
  expect((await sent).postDataJSON()).toEqual({
    business_name: "Fixture Plumbing",
    email: "business@example.test",
    city: "Test City",
    state: "NY",
    website: "https://example.test/",
    note: "Please provide information about this city.",
  });
  await expect(
    page.getByRole("heading", { name: "Inquiry received" }),
  ).toBeFocused();
});

test("an eligible paid sponsor is labeled separately from organic landlord records", async ({
  page,
  request,
}) => {
  await page.goto("/discover?q=Test+City&state=NY");
  const sponsored = page.getByRole("complementary", {
    name: "Sponsored placement",
  });
  await expect(sponsored.getByText("Sponsored", { exact: true })).toBeVisible();
  const ad = sponsored.getByRole("link", { name: "Fixture Plumbing" });
  await expect(ad).toHaveAttribute("rel", /sponsored/);
  await expect(ad).toHaveAttribute("href", "/api/sponsorships/23/visit");
  const click = await request.get("/api/sponsorships/23/visit", {
    maxRedirects: 0,
  });
  expect(click.status()).toBe(302);
  expect(click.headers().location).toBe(
    "https://fixture-business.example/services",
  );
  await expect(page.locator(".resultList")).not.toContainText(
    "Fixture Plumbing",
  );
  await page.goto("/discover?state=NY&q=Other+City");
  await expect(sponsored).toHaveCount(0);
  await page.goto("/discover");
  await expect(sponsored).toHaveCount(0);
});
