import { expect, test } from "@playwright/test";
import { observeAerial } from "../observe-aerial";

test("a temporary USGS outage shows attribution before a fresh request recovers", async ({
  page,
}) => {
  const check = observeAerial(page);
  const encoded = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 480;
    canvas.height = 270;
    return canvas.toDataURL("image/jpeg").split(",")[1];
  });
  let requests = 0;
  await page.route(
    "https://imagery.nationalmap.gov/**/exportImage?**",
    (route) => {
      requests++;
      return requests === 1
        ? route.fulfill({ status: 503, body: "temporarily unavailable" })
        : route.fulfill({
            contentType: "image/jpeg",
            body: Buffer.from(encoded, "base64"),
          });
    },
  );
  await page.goto("/landlords/8/photos");
  await check();
  expect(requests).toBe(2);
});

test("a broken aerial source still fails the live check and keeps its credit", async ({
  page,
}) => {
  const check = observeAerial(page);
  let requests = 0;
  await page.route(
    "https://imagery.nationalmap.gov/**/exportImage?**",
    (route) => {
      requests++;
      return route.fulfill({ status: 404, body: "missing source" });
    },
  );
  await page.goto("/landlords/8/photos");
  await expect(check()).rejects.toThrow(/"status":404/);
  expect(requests).toBe(1);
  await expect(
    page.getByText("Aerial photography is temporarily unavailable."),
  ).toBeVisible();
});
