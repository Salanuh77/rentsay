import { test, expect } from "@playwright/test";

test("granted location replaces a stale state and keeps the chosen radius", async ({ context, page }) => {
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({latitude:39.2904,longitude:-76.6122});
  await page.goto("/discover?state=CA");
  await page.getByLabel("Search radius").selectOption("10");
  await page.getByRole("button", {name:"Near me",exact:true}).click();
  await expect(page).toHaveURL(/lat=39.290/);
  const query=new URL(page.url()).searchParams;
  expect(query.get("lon")).toBe("-76.612");
  expect(query.get("radius_km")).toBe("10");
  expect(query.has("state")).toBe(false);
});

test("a blocked browser location can search a different ZIP area without location permission", async ({page}) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "geolocation", {
    value: { getCurrentPosition(_: unknown, fail: (err:{code:number}) => void) { fail({code:1}); } }
  }));
  await page.goto("/discover?state=CA");
  await page.getByRole("button",{name:"Near me",exact:true}).click();
  await expect(page.getByRole("status")).toContainText("Location permission is blocked");
  await page.getByRole("textbox",{name:"ZIP code",exact:true}).fill("21201");
  await page.getByRole("button",{name:"Search near ZIP"}).click();
  await expect(page).toHaveURL(/lat=39\./);
  const query=new URL(page.url()).searchParams;
  expect(query.has("state")).toBe(false);
  expect(query.get("radius_km")).toBe("25");
});

test("a ZIP with no mapped area leaves the fallback available for retry", async ({page}) => {
  await page.goto("/discover");
  await page.getByRole("button",{name:"Use a ZIP code"}).click();
  await page.getByRole("textbox",{name:"ZIP code",exact:true}).fill("00000");
  await page.getByRole("button",{name:"Search near ZIP"}).click();
  await expect(page.getByRole("status")).toContainText("no mapped area");
  await expect(page.getByRole("button",{name:"Search near ZIP"})).toBeEnabled();
});
