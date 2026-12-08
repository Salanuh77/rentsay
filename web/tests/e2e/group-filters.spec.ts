import { expect, test } from "@playwright/test";
test("landlord type keeps location, resets the cursor and survives search and a profile return", async ({
  page,
}) => {
  await page.goto(
    "/discover?q=Fixture&state=NY&lat=40&lon=-73&radius_km=5&cursor=fixture_page_two",
  );
  const groupNav = page.getByRole("navigation", { name: "Landlord type" });
  await groupNav.getByRole("link", { name: "Companies", exact: true }).click();
  await expect(page).toHaveURL(/group=companies/);
  const query = new URL(page.url()).searchParams;
  expect(Object.fromEntries(query)).toMatchObject({
    group: "companies",
    q: "Fixture",
    state: "NY",
    lat: "40",
    lon: "-73",
    radius_km: "5",
  });
  expect(query.has("cursor")).toBe(false);
  await expect(
    groupNav.getByRole("link", { name: "Companies", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await page.locator(".resultCard").first().click();
  await page
    .getByRole("link", { name: "Landlord directory", exact: true })
    .click();
  await expect(
    groupNav.getByRole("link", { name: "Companies" }),
  ).toHaveAttribute("aria-current", "page");
  await page
    .getByRole("combobox", { name: "State", exact: true })
    .selectOption("CA");
  await expect(page).toHaveURL(/state=CA.*group=companies/);
  await groupNav.getByRole("link", { name: "Housing authorities" }).click();
  await expect(page.locator(".resultCard h3")).toHaveText(
    "Area Fixture Housing Authority",
  );
  await page.getByRole("combobox", { name: /Search by landlord/ }).fill("test");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page).toHaveURL(/q=test.*group=authorities/);
  await groupNav.getByRole("link", { name: "Individual landlords" }).click();
  await expect(page.locator(".resultCard h3")).toHaveText("Zoe Fixture");
  await groupNav.getByRole("link", { name: "All", exact: true }).click();
  await expect(page).not.toHaveURL(/[?&]group=/);
});
