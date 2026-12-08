import {expect, test} from "@playwright/test";

test("a California-filtered visitor can search near a Baltimore ZIP on the live directory", async ({page}) => {
  await page.goto("/discover?state=CA");
  await page.getByRole("button", {name: "Use a ZIP code"}).click();
  await page.getByRole("textbox", {name: "ZIP code", exact: true}).fill("21201");
  await page.getByRole("button", {name: "Search near ZIP"}).click();
  await expect(page).toHaveURL(/radius_km=25/);
  expect(new URL(page.url()).searchParams.has("state")).toBe(false);
  await expect(page.locator(".resultCard").first()).toBeVisible();
});

test("granted location returns real radius results and releases a previous state", async ({page,context}) => {
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({latitude:37.804782,longitude:-122.266673});
  await page.goto("/discover?state=MD");
  await page.getByLabel("Search radius").selectOption("5");
  await page.getByRole("button",{name:"Near me",exact:true}).click();
  await expect(page).toHaveURL(/radius_km=5/);
  await expect(page.locator(".resultCard").first()).toBeVisible();
  expect(new URL(page.url()).searchParams.get("lon")).toBe("-122.267");
  expect(new URL(page.url()).searchParams.has("state")).toBe(false);
});
