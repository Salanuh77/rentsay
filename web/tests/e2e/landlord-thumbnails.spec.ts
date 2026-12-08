import { expect, test, type Locator } from "@playwright/test";

const staticPhotos = "https://maps.googleapis.com/maps/api/streetview?**";
const aerial = "https://imagery.nationalmap.gov/**/exportImage?**";

// The fixture decodes distinct, synthetic images with no request to either publisher.
const sample = (color: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" width="144" height="100"><rect width="144" height="100" fill="${color}"/></svg>`;

async function decoded(figure: Locator) {
  await figure.scrollIntoViewIfNeeded();
  const image = figure.getByRole("img");
  await expect
    .poll(() =>
      image.evaluateAll(
        (nodes) => (nodes[0] as HTMLImageElement)?.naturalWidth || 0,
      ),
    )
    .toBeGreaterThan(0);
  return image;
}

test("landlord rows retain their own addresses through exact photos, Street View, aerial and missing imagery", async ({
  page,
}) => {
  const attempted = new Set<string>();
  await page.route(staticPhotos, async (route) => {
    const query = new URL(route.request().url()).searchParams;
    const location = query.get("location") ?? "";
    attempted.add(location);
    if (location.startsWith("44 Harbor Avenue,")) {
      expect(query.get("return_error_code")).toBe("true");
      expect(query.get("key")).toBe("fixture-only");
      return route.fulfill({
        contentType: "image/svg+xml",
        body: sample("#8ab3d0"),
      });
    }
    return route.fulfill({ status: 404 });
  });
  await page.route(aerial, async (route) => {
    const bbox = new URL(route.request().url()).searchParams
      .get("bbox")!
      .split(",")
      .map(Number);
    const lat = (bbox[1] + bbox[3]) / 2,
      lon = (bbox[0] + bbox[2]) / 2;
    if (
      Math.abs(lat - 40.7315) < 0.00001 &&
      Math.abs(lon + 73.9975) < 0.00001
    ) {
      return route.fulfill({
        contentType: "image/svg+xml",
        body: sample("#90b58e"),
      });
    }
    return route.fulfill({ status: 404 });
  });
  await page.goto("/discover?q=Thumbnail+fixtures");
  const rows = page.locator(".resultList article");
  await expect(rows).toHaveCount(4);
  const media = (index: number) =>
    rows.nth(index).getByRole("figure", { name: "Rental property image" });
  const exact = media(0),
    panorama = media(1),
    overhead = media(2),
    missing = media(3);
  await expect(await decoded(exact)).toHaveAttribute(
    "src",
    "/api/property-photos/41/fixture",
  );
  await expect(
    exact.getByText("Building photo", { exact: true }),
  ).toBeVisible();
  await expect(
    exact.getByRole("link", {
      name: "Photo source and credit: Fixture photographer",
    }),
  ).toHaveAttribute("href", "https://example.test/photographs/41");
  await expect(
    exact.getByRole("link", { name: "Photo license: CC BY 4.0" }),
  ).toHaveAttribute("href", "https://creativecommons.org/licenses/by/4.0/");
  await expect(
    rows.nth(0).locator('a[href="/landlords/501/photos"]'),
  ).toBeVisible();
  const street = await decoded(panorama);
  await expect(street).toHaveAttribute(
    "src",
    /maps\.googleapis\.com\/maps\/api\/streetview/,
  );
  await expect(panorama).toContainText("Street View near");
  await expect(panorama).toContainText("Google Maps");
  await expect(await decoded(overhead)).toHaveAttribute(
    "src",
    /imagery\.nationalmap\.gov/,
  );
  await expect(overhead).toContainText("Aerial view");
  await expect(overhead).toContainText("USDA NAIP");
  await missing.scrollIntoViewIfNeeded();
  await expect(missing).toContainText("No image available");
  await expect(missing.getByRole("img")).toHaveCount(0);
  for (const [index, [id, address]] of [
    [41, "12 Test Lane"],
    [44, "44 Harbor Avenue"],
    [45, "45 Birch Road"],
    [46, "46 Valley Street"],
  ].entries()) {
    const name = await rows.nth(index).getByRole("heading").boundingBox();
    const frame = await media(index).locator(".photoFrame").boundingBox();
    expect(frame!.x + frame!.width).toBeLessThanOrEqual(name!.x);
    expect(name!.y).toBeLessThan(frame!.y + frame!.height);
    await expect(
      rows.nth(index).getByRole("link", { name: String(address), exact: true }),
    ).toHaveAttribute("href", "/properties/" + id);
    await expect(rows.nth(index).locator(".resultCard")).toHaveAttribute(
      "href",
      new RegExp("^/landlords/" + (501 + index) + "[?]"),
    );
  }
  expect(attempted).toContain("44 Harbor Avenue, Test City, NY, 10001, USA");
  expect(attempted).toContain("45 Birch Road, Test City, NY, 10001, USA");
  expect(attempted).toContain("46 Valley Street, Test City, NY, 10001, USA");
});
