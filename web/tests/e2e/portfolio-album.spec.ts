import { test, expect } from "@playwright/test";

test("profile opens an address-indexed, attributed album with keyboard, thumbnails and cursor navigation", async ({
  page,
}) => {
  await page.goto("/landlords/7");
  const preview = page.getByRole("region", {
    name: "Portfolio photos",
    exact: true,
  });
  await expect(preview.getByRole("img")).toHaveAttribute("alt", /12 Test Lane/);
  await preview.getByRole("link", { name: "Open photo album" }).click();
  const viewer = page.getByRole("region", { name: "Property photo viewer" });
  await expect(
    viewer.getByRole("heading", { name: "12 Test Lane" }),
  ).toBeVisible();
  await expect(
    viewer.getByRole("link", { name: /Photo license/ }),
  ).toBeVisible();
  await expect(
    viewer.getByRole("link", { name: "Address evidence" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Previous photo" }),
  ).toBeDisabled();
  await viewer.focus();
  await page.keyboard.press("ArrowRight");
  await expect(viewer.getByRole("img", { name: /Courtyard/ })).toBeVisible();
  await page.getByRole("button", { name: "Next photo" }).click();
  await expect(
    viewer.getByRole("heading", { name: "43 Rainier Street" }),
  ).toBeVisible();
  await expect(viewer.getByRole("heading").getByRole("link")).toHaveAttribute(
    "href",
    "/properties/43",
  );
  await expect(page.getByRole("button", { name: "Next photo" })).toBeDisabled();
  await page
    .getByRole("button", { name: "Show photo 1 at 12 Test Lane" })
    .click();
  await expect(
    viewer.getByRole("img", { name: /façade photographed at 12/ }),
  ).toBeVisible();
  const index = page.getByRole("complementary", {
    name: "Album address index",
  });
  await expect(index.getByRole("link", { name: "12 Test Lane" })).toHaveCount(
    1,
  );
  await page.getByRole("link", { name: "Current", exact: true }).click();
  await expect(viewer.getByRole("heading")).toHaveText("43 Rainier Street");
});

test("geographic imagery is labeled and street view waits for an explicit action", async ({
  page,
}) => {
  await page.goto("/landlords/8/photos");
  await expect(
    page.getByText(/No exact property photos are available/),
  ).toBeVisible();
  await expect(
    page.getByRole("img", { name: /Overhead photograph of the area/ }),
  ).toBeAttached();
  await expect(page.getByRole("link", { name: "USDA NAIP" })).toBeVisible();
  await expect(
    page.getByRole("link", { name: /Open nearby street view in Google Maps/ }),
  ).toHaveAttribute("href", /map_action=pano/);
  await expect(page.locator("iframe")).toHaveCount(0);
  await page.goto("/landlords/9/photos");
  await expect(
    page.getByRole("heading", { name: "No imagery available" }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "View property relationships" }),
  ).toHaveAttribute("href", "/landlords/9#portfolio");
});

test("pagination retries without losing the selected photo or interrupting a return to an earlier image", async ({
  page,
}) => {
  let attempts = 0;
  let release!: () => void;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/landlords/7/photos?**", async (route) => {
    attempts++;
    if (attempts === 1) return route.fulfill({ status: 503 });
    await gate;
    return route.continue();
  });
  await page.goto("/landlords/7/photos");
  const viewer = page.getByRole("region", { name: "Property photo viewer" });
  const next = viewer.getByRole("button", { name: "Next photo" });
  await next.click();
  await next.click();
  await expect(
    page.getByRole("alert", { name: "" }).filter({ hasText: "Try again" }),
  ).toBeVisible();
  await expect(viewer.getByRole("img", { name: /Courtyard/ })).toBeVisible();
  await next.click();
  await expect.poll(() => attempts).toBe(2);
  await viewer.getByRole("button", { name: "Previous photo" }).click();
  release();
  await expect(
    page.getByRole("button", { name: /Show photo 3/ }),
  ).toBeVisible();
  await expect(
    viewer.getByRole("img", { name: /façade photographed at 12/ }),
  ).toBeVisible();
});
