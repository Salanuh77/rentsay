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

test("a slow device fix succeeds on the second acquisition without changing the radius", async ({ page }) => {
  await page.addInitScript(() => {
    let calls = 0;
    Object.defineProperty(navigator, "geolocation", {value: {
      getCurrentPosition(ok: PositionCallback, fail: PositionErrorCallback, options: PositionOptions) {
        calls++;
        if (calls === 1) fail({code: 3} as GeolocationPositionError);
        else if (options.enableHighAccuracy) ok({coords: {latitude: 42.3601, longitude: -71.0589}} as GeolocationPosition);
      },
    }});
  });
  await page.goto("/discover?state=CA");
  await page.getByLabel("Search radius").selectOption("10");
  await page.getByRole("button", {name:"Near me", exact:true}).click();
  await expect(page).toHaveURL(/lat=42.360/);
  expect(new URL(page.url()).searchParams.get("radius_km")).toBe("10");
});

test("a silent desktop provider can be replaced by an explicit network city lookup", async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "geolocation", {value: {getCurrentPosition() {}}}));
  let requests = 0;
  await page.route("**/api/location/area", route => {
    requests++;
    return route.fulfill({json:{city:"Boston",state:"MA",lat:42.36,lon:-71.06}});
  });
  await page.goto("/discover?state=CA");
  await page.getByRole("button", {name:"Near me", exact:true}).click();
  expect(requests).toBe(0);
  await page.getByRole("button", {name:"Use my approximate city"}).click();
  await expect(page).toHaveURL(/lat=42.360/);
  await expect(page.getByText("Searching near Boston, MA (approximate).")).toBeVisible();
  expect(requests).toBe(1);
});

test("a late device callback cannot replace a renter's ZIP search", async ({page}) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "geolocation", {value: {
    getCurrentPosition(ok: PositionCallback) {
      document.addEventListener("deliver-late-fix", () => ok({coords: {latitude:1, longitude:2}} as GeolocationPosition), {once:true});
    },
  }}));
  await page.goto("/discover?state=CA");
  await page.getByRole("button",{name:"Near me",exact:true}).click();
  await page.getByRole("button",{name:"Use a ZIP code"}).click();
  await page.getByRole("textbox",{name:"ZIP code",exact:true}).fill("21201");
  await page.getByRole("button",{name:"Search near ZIP"}).click();
  await expect(page).toHaveURL(/lat=39\./);
  await page.evaluate(() => document.dispatchEvent(new Event("deliver-late-fix")));
  expect(new URL(page.url()).searchParams.get("lat")).toMatch(/^39\./);
});

test("anyone outside the city database can still search a ZIP", async ({page}) => {
  await page.route("**/api/location/area", route => route.fulfill({status:404,json:{}}));
  await page.goto("/discover");
  await page.getByRole("button", {name:"Use my approximate city"}).click();
  await expect(page.getByRole("status")).toContainText("couldn’t match");
  await expect(page.getByRole("textbox",{name:"ZIP code",exact:true})).toBeVisible();
});

test("a browser that never calls back stops its spinner and leaves ZIP usable", async ({page}) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "geolocation", {value: {getCurrentPosition() {}}}));
  await page.goto("/discover");
  await page.clock.install();
  const near = page.getByRole("button", {name:"Near me", exact:true});
  await near.click();
  await expect(near).toBeDisabled();
  await page.clock.fastForward(25000);
  await expect(near).toBeEnabled();
  await expect(page.getByRole("textbox", {name:"ZIP code", exact:true})).toBeVisible();
});

test("Near me automatically recovers a granted device timeout using the labeled city estimate", async ({context,page}) => {
  await context.grantPermissions(["geolocation"]);
  await page.addInitScript(() => Object.defineProperty(navigator, "geolocation", {value: {
    getCurrentPosition(_: unknown, fail: PositionErrorCallback) { fail({code:3} as GeolocationPositionError); },
  }}));
  await page.route("**/api/location/area", route => route.fulfill({json:{city:"Boston",state:"MA",lat:42.36,lon:-71.06}}));
  await page.goto("/discover?state=CA");
  await page.getByRole("button", {name:"Near me",exact:true}).click();
  await expect(page.getByText("Searching near Boston, MA (approximate).")).toBeVisible();
  expect(new URL(page.url()).searchParams.has("state")).toBe(false);
});
