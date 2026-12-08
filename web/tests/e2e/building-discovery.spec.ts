import { expect, test } from "@playwright/test";

test("switching search types and landlord groups retains an approximate area until the state changes", async ({
  page,
}) => {
  await page.goto("/discover?lat=40&lon=-73&radius_km=25&area=Testville");
  await page.getByRole("link", { name: "Landlord name", exact: true }).click();
  await expect(page).toHaveURL(url => url.searchParams.get("search") === "landlord");
  await page
    .getByRole("navigation", { name: "Landlord type" })
    .getByRole("link", { name: "Companies" })
    .click();
  await expect(page).toHaveURL(url => url.searchParams.get("group") === "companies");
  const params = new URL(page.url()).searchParams;
  expect(params.get("area")).toBe("Testville");
  expect(params.get("search")).toBe("landlord");
  await page
    .getByRole("combobox", { name: "State", exact: true })
    .selectOption("NY");
  await expect(page).toHaveURL(/state=NY/);
  await expect(
    page.getByRole("combobox", { name: /Search by landlord/ }),
  ).toBeVisible();
  expect(new URL(page.url()).searchParams.has("area")).toBe(false);
});

test("Discover opens a building by keyboard and preserves the search mode in browser history", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("link", {name:"Building address",exact:true}).click();
  const input = page.getByRole("combobox", {
    name: /Search by street address/,
  });
  await input.fill("12 Test");
  await expect(
    page.getByRole("option", { name: /12 Test Lane/ }),
  ).toBeVisible();
  await input.press("ArrowDown");
  await input.press("Enter");
  await expect(page).toHaveURL(/\/properties\/41$/);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(
    "12 Test Lane",
  );
  await page.goBack();
  await page.getByRole("link", { name: "Landlord name", exact: true }).click();
  await expect(
    page.getByRole("combobox", { name: /Search by landlord/ }),
  ).toBeVisible();
  await page.goBack();
  await expect(input).toBeVisible();
});

test("a state address search shows a credited building and direct access to reviews on narrow screens", async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await page.goto("/discover?state=NY&search=address");
  const review = page.getByRole("navigation", { name: "Main navigation" });
  await expect(
    review.getByRole("link", { name: "Find a building" }),
  ).toBeVisible();
  await expect(
    page.locator("header").getByRole("link", { name: "Write a review" }),
  ).toBeVisible();
  await page
    .getByRole("combobox", { name: /Search by street address/ })
    .fill("Test");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page).toHaveURL(/\/properties\?q=Test&state=NY$/);
  await expect(
    page.getByRole("link", { name: "View property at 12 Test Lane" }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: /Photo source and credit/ }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});
