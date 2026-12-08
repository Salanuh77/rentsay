import {
  expect,
  test,
  type APIRequestContext,
  type Page,
} from "@playwright/test";

// The provider's browser key is embedded in the iframe request URL.
test.use({ trace: "off", video: "off", screenshot: "off" });

async function openOaklandProperty(page: Page, request: APIRequestContext) {
  const response = await request.get(
    "/api/properties?q=1621+Harrison+St&state=CA&limit=8",
  );
  expect(response.ok()).toBeTruthy();
  const rows: {
    items: { id: number; address: string; city: string; state: string }[];
  } = await response.json();
  const property = rows.items.find(
    (row) =>
      row.address.toLowerCase() === "1621 harrison st" &&
      row.city.toLowerCase() === "oakland" &&
      row.state === "CA",
  );
  expect(
    property,
    "Oakland address is present in the live directory",
  ).toBeDefined();
  await page.goto("/properties/" + property!.id, {
    waitUntil: "domcontentloaded",
  });
  await expect(
    page.getByRole("heading", { name: property!.address, level: 1 }),
  ).toBeVisible();
}

test("Oakland's aerial photograph loads from USGS with the source credits visible", async ({
  page,
  request,
}) => {
  await openOaklandProperty(page, request);
  const image = page.getByRole("img", {
    name: /Overhead photograph of the area around 1621 Harrison St/i,
  });
  await image.scrollIntoViewIfNeeded();
  await expect
    .poll(() =>
      image.evaluate((el: HTMLImageElement) => {
        return (
          el.complete &&
          el.naturalWidth === 480 &&
          el.naturalHeight === 270 &&
          new URL(el.currentSrc).hostname === "imagery.nationalmap.gov"
        );
      }),
    )
    .toBeTruthy();
  const caption = image.locator("..").locator("figcaption");
  await expect(caption.getByRole("link", { name: "USDA NAIP" })).toBeVisible();
  await expect(
    caption.getByRole("link", { name: "USGS The National Map" }),
  ).toBeVisible();
});

test("Oakland Street View waits for the renter and then renders Google panorama tiles", async ({
  page,
  request,
  baseURL,
}) => {
  let embeds = 0,
    successfulTiles = 0;
  page.on("response", (response) => {
    const url = new URL(response.url());
    if (
      url.hostname === "www.google.com" &&
      url.pathname === "/maps/embed/v1/streetview" &&
      response.status() === 200
    )
      embeds++;
    if (
      url.hostname === "streetviewpixels-pa.googleapis.com" &&
      /tile/i.test(url.pathname) &&
      response.ok() &&
      response.headers()["content-type"]?.startsWith("image/")
    )
      successfulTiles++;
  });
  await openOaklandProperty(page, request);
  const section = page.getByRole("region", {
    name: /Street imagery near 1621 Harrison St/i,
  });
  await expect(section).toBeVisible();
  const iframe = section.locator("iframe");
  await expect(iframe).toHaveCount(0);
  expect(embeds).toBe(0);
  const trigger = section.getByRole("button", {
    name: "Show nearby street view",
  });
  const preview = ["localhost", "127.0.0.1", "[::1]"].includes(
    new URL(baseURL!).hostname,
  );
  if (preview && !(await trigger.count())) {
    await expect(
      section.getByRole("link", {
        name: "Open nearby street view in Google Maps",
      }),
    ).toBeVisible();
    test.skip(
      true,
      "The local preview exposes the Maps link when a browser key is unconfigured.",
    );
  }
  await trigger.click();
  await expect(iframe).toBeVisible();
  await expect
    .poll(() => embeds, {
      timeout: 20000,
      message: "Google accepted the requested panorama embed",
    })
    .toBeGreaterThan(0);
  await expect
    .poll(() => successfulTiles, {
      timeout: 25000,
      message: "Google returned actual panorama tile images",
    })
    .toBeGreaterThan(1);
  await expect(
    section.frameLocator("iframe").locator("canvas:visible").first(),
  ).toBeVisible();
  await expect(
    section.getByRole("link", {
      name: "Open nearby street view in Google Maps",
    }),
  ).toBeVisible();
});
test("Oakland property map opens at the requested address and keeps its Google attribution", async ({ page, request }) => {
  await openOaklandProperty(page, request);
  const region = page.getByRole("region", { name: /Street imagery near 1621 Harrison St/i });
  const external = region.getByRole("link", { name: "Open address in Google Maps" });
  const address = new URL((await external.getAttribute("href"))!);
  expect(address.searchParams.get("query")).toMatch(/1621 Harrison St.*Oakland.*CA/i);
  await expect(region.locator("iframe")).toHaveCount(0);
  const button = region.getByRole("button", { name: "Show property map" });
  if (!await button.count()) {
    expect(new URL(page.url()).hostname).toMatch(/^(localhost|127\.0\.0\.1)$/);
    return;
  }
  const accepted = page.waitForResponse(response => {
    const url = new URL(response.url());
    return url.hostname === "www.google.com" && url.pathname === "/maps/embed/v1/place" && response.ok();
  });
  await button.click();
  await accepted;
  await expect(region.getByTitle(/Google map of 1621 Harrison St/i)).toBeVisible();
  await expect(button).toHaveAttribute("aria-pressed", "true");
});
