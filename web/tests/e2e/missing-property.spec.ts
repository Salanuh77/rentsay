import { expect, test } from "@playwright/test";

test("a renter sees local coverage, signs in and submits an editable missing address from the original search", async ({
  page,
}) => {
  await page.goto("/properties?q=221+Missing+Lane&state=NY");
  await expect(
    page.getByRole("heading", { name: "No matching rental properties" }),
  ).toBeVisible();
  const coverage = page.getByRole("complementary", { name: "State coverage" });
  await expect(coverage).toContainText("Fixture rental register");
  await expect(
    coverage.getByRole("link", { name: "View New York sources and coverage" }),
  ).toHaveAttribute("href", "/coverage/NY");
  await page.getByRole("link", { name: "Report a missing property" }).click();
  await page.getByRole("link", { name: "Sign in to contribute" }).click();
  await page.getByLabel("Public alias", { exact: true }).fill("fixture_renter");
  await page.getByLabel("Password", { exact: true }).fill("example-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByLabel("Rental street address")).toHaveValue(
    "221 Missing Lane",
  );
  await expect(
    page.getByRole("combobox", { name: "State", exact: true }),
  ).toHaveValue("NY");
  await page.getByLabel("Rental street address").fill("221 Missing Lane North");
  await page.getByLabel("City", { exact: true }).fill("Test City");
  await page.getByLabel("ZIP code").fill("12345");
  const submit = page.waitForRequest(
    (r) => r.method() === "POST" && r.url().endsWith("/api/submissions"),
  );
  await page.getByRole("button", { name: "Submit for review" }).click();
  expect((await submit).postDataJSON()).toMatchObject({
    address: "221 Missing Lane North",
    city: "Test City",
    state: "NY",
    zip: "12345",
  });
  await page.getByRole("link", { name: "Return to property search" }).click();
  await expect(page.getByLabel("Street address, city or ZIP code")).toHaveValue(
    "221 Missing Lane",
  );
});

test("a missing photograph offers all address records before proposing a new rental", async ({
  page,
}) => {
  await page.goto("/properties?state=CA&has_photo=1");
  await expect(
    page.getByRole("heading", { name: "No matching photographed properties" }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Report a missing property" }),
  ).toHaveCount(0);
  await page.getByRole("link", { name: "Search all property records" }).click();
  await expect(page).toHaveURL(/\/properties\?state=CA$/);
});
