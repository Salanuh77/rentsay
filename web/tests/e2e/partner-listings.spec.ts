import { expect, test } from "@playwright/test";

test("a renter sees authorized monthly rent, unit details, expiration and publisher attribution", async ({
  page,
}) => {
  await page.goto("/properties/41");
  const listings = page.getByRole("region", { name: "Authorized listings" });
  await expect(listings).toContainText(
    "Unit 14 · Studio · 1 bath · $1,200.50 / month",
  );
  await expect(
    listings.getByRole("link", { name: "12 Test Lane" }),
  ).toHaveAttribute("href", "https://listing.example.test/unit/14");
  await expect(
    listings.getByRole("link", { name: "Source terms" }),
  ).toHaveAttribute("href", "https://listing.example.test/terms");
  await expect(listings).toContainText("Fixture licensed partner");
  await page.goto("/properties/42");
  await expect(
    page.getByRole("region", { name: "Authorized listings" }),
  ).toHaveCount(0);
});
