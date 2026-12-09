import { expect, test } from "@playwright/test";

test("a Louisville rental resolves to its Census state, county and place with official boundary evidence", async ({
  page,
  request,
}) => {
  const found = await request.get("/api/properties", {
    params: { state: "KY", q: "1516 S 12th St", limit: 8 },
  });
  expect(found.ok()).toBe(true);
  const properties = (await found.json()).items as {
    id: number;
    address: string;
    city: string;
  }[];
  const rental = properties.find(
    (p) =>
      p.address.toLowerCase() === "1516 s 12th st" &&
      p.city.toLowerCase() === "louisville",
  );
  expect(rental).toBeDefined();
  await page.goto("/coverage/geographies?property_id=" + rental!.id);
  await expect(
    page.getByRole("heading", { name: "Areas containing " + rental!.address }),
  ).toBeVisible();
  for (const name of [
    "Kentucky",
    "Jefferson County, KY",
    "Louisville city, KY",
  ]) {
    await expect(
      page.getByRole("rowheader", { name, exact: true }),
    ).toBeVisible();
  }
  const county = page
    .getByRole("row")
    .filter({
      has: page.getByRole("rowheader", { name: "Jefferson County, KY", exact: true }),
    });
  await expect(county).toContainText("21111");
  await expect(
    county.getByRole("link", { name: "Census ZIP" }),
  ).toHaveAttribute("href", /^https:\/\/www2\.census\.gov\//);
  const geojson = await county
    .getByRole("link", { name: "GeoJSON" })
    .getAttribute("href");
  const response = await request.get(geojson!);
  expect(response.ok()).toBe(true);
  const feature = await response.json();
  expect(feature).toMatchObject({
    type: "Feature",
    id: "21111",
    properties: { name: "Jefferson County", layer: "county", vintage: 2025 },
    geometry: { type: "MultiPolygon" },
  });
  expect(feature.geometry.coordinates.length).toBeGreaterThan(0);
});
