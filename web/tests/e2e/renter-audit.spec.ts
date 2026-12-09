import { expect, test as base, type Page } from "@playwright/test";

type Audit = { widths: () => Promise<[number, number]> };
const test = base.extend<{ audit: Audit }>({
  audit: [
    async ({ page }, use, info) => {
      const cdp = await page.context().newCDPSession(page);
      const exceptions: string[] = [],
        errorStatuses: number[] = [],
        logLevels: Record<string, number> = {};
      await Promise.all([
        cdp.send("Runtime.enable"),
        cdp.send("Log.enable"),
        cdp.send("Network.enable"),
      ]);
      const version = await cdp.send("Browser.getVersion");
      cdp.on("Runtime.exceptionThrown", (e) =>
        exceptions.push(e.exceptionDetails.text),
      );
      cdp.on("Log.entryAdded", (e) => {
        const level = e.entry.level;
        logLevels[level] = (logLevels[level] || 0) + 1;
      });
      cdp.on("Network.responseReceived", (e) => {
        if (e.response.status >= 400) errorStatuses.push(e.response.status);
      });
      await use({
        widths: async () => {
          const m = await cdp.send("Page.getLayoutMetrics");
          return [m.cssLayoutViewport.clientWidth, m.cssContentSize.width];
        },
      });
      await info.attach("chrome-protocol-summary", {
        body: JSON.stringify(
          { browser: version.product, logLevels, errorStatuses, exceptions },
          null,
          2,
        ),
        contentType: "application/json",
      });
      expect(exceptions, "uncaught Chrome runtime exceptions").toEqual([]);
      await cdp.detach();
    },
    { auto: true },
  ],
});

const search = (p: Page) =>
  p.getByLabel("Search by landlord, company or address");
test("documented rental roles control profile and direct review entry points", async ({
  page,
}) => {
  await page.goto("/landlords/8");
  await expect(
    page.locator("main").getByRole("link", { name: "Write a review" }),
  ).toHaveCount(0);
  await page.goto("/landlords/8/review");
  await expect(
    page.getByRole("heading", {
      level: 1,
      name: "Rental relationship unconfirmed",
    }),
  ).toBeVisible();
  await page.goto("/landlords/9/review");
  await expect(
    page.getByRole("heading", { name: "Sign in to review" }),
  ).toBeVisible();
});
async function session(page: Page) {
  await page
    .context()
    .addCookies([
      { name: "fixture_auth", value: "1", url: "http://127.0.0.1:4311" },
    ]);
}
async function fillReview(page: Page) {
  await page.getByRole("radio", { name: "4 out of 5" }).check();
  await page.getByLabel("Rental property (optional)").selectOption("41");
  await page.getByLabel("Start month").fill("2023-02");
  await page.getByLabel("End or latest month").fill("2023-04");
  await page
    .getByLabel("Your experience")
    .fill("My maintenance request was completed within three days.");
  await page.getByLabel("Would you rent from them again?").selectOption("yes");
  await page.getByText("Category ratings (optional)").click();
  await page
    .getByRole("combobox", { name: "Communication", exact: true })
    .selectOption("5");
}

test("autocomplete supports arrows, Escape, Enter and returning to the typed search", async ({
  page,
}) => {
  await page.goto("/discover?q=Housing&state=NY");
  const input = search(page);
  await input.fill("Fixture");
  await expect(
    page.getByRole("option", { name: /Fixture Housing Cooperative/ }),
  ).toBeVisible();
  await input.press("ArrowDown");
  await expect(input).toHaveAttribute("aria-activedescendant", /.+/);
  await input.press("Escape");
  await expect(input).toBeFocused();
  await expect(input).toHaveAttribute("aria-expanded", "false");
  await input.press("ArrowDown");
  await expect(
    page
      .getByRole("listbox", { name: "Suggested profiles" })
      .getByRole("option", { selected: true }),
  ).toHaveCount(1);
  await input.press("Enter");
  await expect(
    page.getByRole("heading", { name: "Fixture Housing Cooperative" }),
  ).toBeVisible();
  await page.locator("a.back").click();
  await expect(page).toHaveURL(/q=Fixture&state=NY/);
  await expect(search(page)).toHaveValue("Fixture");
});

test("a renter can type before hydration and return to that search from a suggestion", async ({ page }) => {
  let allowScripts!: () => void;
  const ready = new Promise<void>((resolve) => { allowScripts = resolve; });
  await page.route("**/_next/static/**/*.js*", async (route) => {
    await ready;
    await route.continue();
  });
  await page.goto("/discover?q=Housing&state=NY", { waitUntil: "commit" });
  const field = search(page);
  try {
    await field.fill("Fixture");
  } finally {
    allowScripts();
  }
  const suggestion = page.getByRole("option", { name: /Fixture Housing Cooperative/ });
  await expect(suggestion).toHaveAttribute("href", /back=%2Fdiscover%3Fq%3DFixture%26state%3DNY/);
  await field.press("ArrowDown");
  await field.press("Enter");
  await page.locator("a.back").click();
  await expect(page).toHaveURL(/q=Fixture&state=NY/);
  await expect(search(page)).toHaveValue("Fixture");
});

test("cursor and state survive a profile round trip and changing state starts at the first page", async ({
  page,
}) => {
  await page.goto("/discover?q=Fixture&state=NY");
  await expect(
    page.locator(".resultCard").filter({hasText:"Rental in Test City, NY"}).getByText("Historical relationship"),
  ).toBeVisible();
  await page.getByRole("link", { name: "Next profiles" }).click();
  await expect(page).toHaveURL(/cursor=fixture_page_two/);
  await page.getByRole("link", { name: /Fixture Housing Cooperative/ }).click();
  await page.locator("a.back").click();
  await expect(page).toHaveURL(/cursor=fixture_page_two/);
  await page
    .getByRole("combobox", { name: "State", exact: true })
    .selectOption("IL");
  await expect(page).toHaveURL(/q=Fixture&state=IL$/);
  await page.goBack();
  await expect(page).toHaveURL(/cursor=fixture_page_two/);
  await expect(
    page.getByRole("combobox", { name: "State", exact: true }),
  ).toHaveValue("NY");
});

test("radius selector tracks the restored history entry", async ({ page }) => {
  await page.goto("/discover?lat=39&lon=-76&radius_km=5");
  const radius = page.getByRole("combobox", { name: "Search radius" });
  await radius.selectOption("50");
  await expect(page).toHaveURL(/radius_km=50/);
  await page.goBack();
  await expect(page).toHaveURL(/radius_km=5$/);
  await expect(radius).toHaveValue("5");
});

test("long search terms wrap on a 320-pixel screen", async ({
  page,
  audit,
}) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await page.goto("/discover?q=" + "address".repeat(22));
  await page.evaluate(() => document.fonts.ready);
  const [viewport, content] = await audit.widths();
  expect(await page.evaluate(() => window.innerWidth)).toBe(320);
  expect(content).toBeLessThanOrEqual(viewport + 1);
  await page
    .getByRole("link", { name: "Clear filters" })
    .scrollIntoViewIfNeeded();
  await expect(
    page.getByRole("link", { name: "Clear filters" }),
  ).toBeInViewport();
});

test("slow suggestions for a previous term disappear immediately and cannot replace the next response", async ({
  page,
}) => {
  await page.goto("/discover?search=landlord");
  await search(page).fill("Fixture");
  await expect(
    page.getByRole("option", { name: /Fixture Housing Cooperative/ }),
  ).toBeVisible();
  let release!: () => void;
  const hold = new Promise<void>((r) => {
    release = r;
  });
  await page.route("**/api/landlords?**", async (route) => {
    const q = new URL(route.request().url()).searchParams.get("q");
    if (q === "second") await hold;
    await route
      .fulfill({
        json: {
          items: [{ id: 9, name: q + " match", city: "Fixture", state: "NY" }],
        },
      })
      .catch(() => {});
  });
  await search(page).fill("second");
  try {
    await expect(
      page.getByRole("option", { name: /Fixture Housing Cooperative/ }),
    ).toHaveCount(0, { timeout: 700 });
    await page
      .waitForRequest((r) => r.url().includes("q=second"), { timeout: 1000 })
      .catch(() => {});
    await search(page).fill("third");
    await expect(page.getByText("third match")).toBeVisible();
  } finally {
    release();
  }
  await expect(page.getByText("second match")).toHaveCount(0);
});

test("unavailable search can recover through a new query", async ({ page }) => {
  await page.goto("/discover?q=source-offline");
  await expect(
    page.getByRole("heading", {
      name: "The directory is temporarily unavailable",
    }),
  ).toBeVisible();
  await search(page).fill("Fixture");
  await search(page).press("Enter");
  await expect(
    page.getByRole("link", { name: /Fixture Housing Cooperative/ }),
  ).toBeVisible();
});

test("no-coordinate portfolios avoid empty map panes and recover on a geocoded page", async ({
  page,
}) => {
  await page.route("https://tiles.openfreemap.org/styles/positron", (route) =>
    route.fulfill({
      contentType: "application/json",
      json: {
        version: 8,
        sources: {},
        layers: [
          {
            id: "base",
            type: "background",
            paint: { "background-color": "#eeeeee" },
          },
        ],
      },
    }),
  );
  await page.goto("/landlords/7");
  await expect(
    page.getByText("Coordinates unavailable for this page."),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Documented property locations" }),
  ).toHaveCount(0);
  await page.getByRole("link", { name: "More properties" }).click();
  await expect(page.getByText("14 Test Lane", { exact: true })).toBeVisible();
  await expect(page.locator(".maplibregl-marker")).toHaveCount(1);
  await expect(
    page.getByText("Coordinates unavailable for this page."),
  ).toHaveCount(0);
});

test("a blocked basemap leaves addresses available and supports explicit retry", async ({
  page,
}) => {
  let attempts = 0;
  await page.route("https://tiles.openfreemap.org/styles/positron", (route) =>
    ++attempts === 1
      ? route.abort("failed")
      : route.fulfill({
          contentType: "application/json",
          json: {
            version: 8,
            sources: {},
            layers: [
              {
                id: "base",
                type: "background",
                paint: { "background-color": "#eeeeee" },
              },
            ],
          },
        }),
  );
  await page.goto("/landlords/7?property_cursor=41");
  await expect(page.getByText("14 Test Lane", { exact: true })).toBeVisible();
  const retry = page.getByRole("button", { name: "Retry map" });
  await expect(retry).toBeVisible();
  await retry.click();
  await expect.poll(() => attempts).toBeGreaterThan(1);
  await expect(retry).toHaveCount(0);
  await expect(page.locator(".maplibregl-marker")).toHaveCount(1);
});

test("invalid tenancy dates stay on the form and do not submit", async ({
  page,
}) => {
  await session(page);
  await page.goto("/landlords/7/review");
  await fillReview(page);
  let mutations = 0;
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().endsWith("/reviews")) mutations++;
  });
  const end = page.getByLabel("End or latest month");
  await end.fill("2023-01");
  await page.getByRole("button", { name: "Submit for moderation" }).click();
  await expect(end).toBeFocused();
  expect(
    await end.evaluate((el: HTMLInputElement) => el.validity.rangeUnderflow),
  ).toBe(true);
  expect(mutations).toBe(0);
});

test("server rejects a duplicate review while keeping private fields and guiding focus", async ({
  page,
}) => {
  await session(page);
  await page.goto("/landlords/7/review");
  await fillReview(page);
  await page.route("**/api/landlords/7/reviews", (r) =>
    r.fulfill({
      status: 409,
      json: { error: "This tenancy already has a review." },
    }),
  );
  await page.getByRole("button", { name: "Submit for moderation" }).click();
  const failure = page.locator("main").getByRole("alert");
  await expect(failure).toBeFocused();
  await expect(failure).toHaveText(/tenancy already/);
  await expect(page.getByLabel("Start month")).toHaveValue("2023-02");
  await expect(page.getByLabel("Your experience")).toHaveValue(/maintenance/);
});

test("session expiration allows sign-in without leaving the review draft", async ({
  page,
}) => {
  await session(page);
  await page.goto("/landlords/7/review");
  await fillReview(page);
  await page.route(
    "**/api/landlords/7/reviews",
    (r) => r.fulfill({ status: 401, json: { error: "Sign in again." } }),
    { times: 1 },
  );
  await page.getByRole("button", { name: "Submit for moderation" }).click();
  const signIn = page.getByRole("link", { name: "Sign in in a new tab" });
  await expect(signIn).toHaveAttribute("target", "_blank");
  await expect(page.getByLabel("Your experience")).toHaveValue(/maintenance/);
  await page.getByRole("button", { name: "Submit for moderation" }).click();
  await expect(
    page.getByRole("heading", { name: "Review submitted" }),
  ).toBeVisible();
});

test("geolocation denial leaves textual search and state selection available", async ({
  page,
}) => {
  await page.addInitScript(() =>
    Object.defineProperty(navigator, "geolocation", {
      value: { getCurrentPosition: (_: unknown, fail: () => void) => fail() },
    }),
  );
  await page.goto("/discover");
  await page.getByRole("button", { name: "Near me" }).click();
  await expect(page.getByRole("status")).toContainText(
    "Location could not be accessed",
  );
  await page
    .getByRole("combobox", { name: "State", exact: true })
    .selectOption("HI");
  await expect(
    page.getByRole("heading", { name: "Landlords with rentals in Hawaii" }),
  ).toBeVisible();
});
