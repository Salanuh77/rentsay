import {expect, test} from "@playwright/test";

test("a California-filtered visitor can search near a Baltimore ZIP on the live directory", async ({page}) => {
  await page.goto("/discover?state=CA");
  await page.getByRole("button", {name: "Use a ZIP code"}).click();
  await page.getByRole("textbox", {name: "ZIP code", exact: true}).fill("21201");
  await page.getByRole("button", {name: "Search near ZIP"}).click();
  await expect(page).toHaveURL(/radius_km=25/);
  expect(new URL(page.url()).searchParams.has("state")).toBe(false);
  await expect(page.locator("#directory-results .resultCard").first()).toBeVisible();
});

test("granted location returns real radius results and releases a previous state", async ({page,context}) => {
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({latitude:37.804782,longitude:-122.266673});
  await page.goto("/discover?state=MD");
  await page.getByLabel("Search radius").selectOption("5");
  await page.getByRole("button",{name:"Near me",exact:true}).click();
  await expect(page).toHaveURL(/radius_km=5/);
  await expect(page.locator("#directory-results .resultCard").first()).toBeVisible();
  expect(new URL(page.url()).searchParams.get("lon")).toBe("-122.267");
  expect(new URL(page.url()).searchParams.has("state")).toBe(false);
});

test("a device timeout retries and returns live results for the acquired point", async ({page}) => {
  await page.addInitScript(() => {
    let attempts = 0;
    Object.defineProperty(navigator, "geolocation", {value: {
      getCurrentPosition(ok: PositionCallback, error: PositionErrorCallback) {
        if (++attempts === 1) error({code:3} as GeolocationPositionError);
        else ok({coords:{latitude:37.804782,longitude:-122.266673}} as GeolocationPosition);
      },
    }});
  });
  await page.goto("/discover");
  await page.getByRole("button",{name:"Near me",exact:true}).click();
  await expect(page).toHaveURL(/lat=37.805/);
  await expect(page.locator("#directory-results .resultCard").first()).toBeVisible();
});

test("the production network estimate resolves to an explicitly labeled area or offers a ZIP lookup", async ({page}) => {
  await page.goto("/discover");
  const lookup = page.waitForResponse(response => new URL(response.url()).pathname === "/api/location/area");
  await page.getByRole("button",{name:"Use my approximate city"}).click();
  const response = await lookup;
  if (response.status() === 404) {
    await expect(page.getByRole("textbox",{name:"ZIP code",exact:true})).toBeVisible();
  } else {
    expect(response.status()).toBe(200);
    await expect(page).toHaveURL(/area=/);
    await expect(page.getByText(/^Searching near .*\(approximate\)\.$/)).toBeVisible();
  }
});
