import { expect, test } from "@playwright/test";

test("Blackstone Apartments retains its photographer credits and separate views in the landlord album", async ({
  page,
  request,
}) => {
  const find = await request.get("/api/properties", {
    params: { q: "102 19TH ST E", state: "MN", limit: 12 },
  });
  expect(find.ok()).toBeTruthy();
  const listings = (await find.json()).items as {
    id: number;
    address: string;
    city: string;
  }[];
  const building = listings.find(
    (row) =>
      row.address.toUpperCase() === "102 19TH ST E" &&
      row.city.toLowerCase() === "minneapolis",
  );
  expect(building).toBeTruthy();
  const record = await request.get("/api/properties/" + building!.id);
  const property = await record.json();
  const landlord = property.relationships.find(
    (row: { name: string }) => row.name.toUpperCase() === "STEVENS COMM ASSN",
  );
  expect(landlord).toBeTruthy();
  const album = await request.get(
    "/api/landlords/" + landlord.landlord_id + "/photos",
    { params: { limit: 12 } },
  );
  expect(album.ok()).toBeTruthy();
  const rows = (await album.json()).items as {
    property_id: number;
    url: string;
    source_url: string;
    license_url: string;
    attribution: string;
  }[];
  const blackstone = rows.filter((row) => row.property_id === building!.id);
  expect(new Set(blackstone.map((row) => row.url)).size).toBeGreaterThanOrEqual(
    2,
  );
  await page.goto("/landlords/" + landlord.landlord_id);
  await page
    .getByRole("region", { name: "Portfolio photos", exact: true })
    .getByRole("link", { name: "Open photo album" })
    .click();
  const viewer = page.getByRole("region", { name: "Property photo viewer" });
  for (const [index, photo] of rows.slice(0, 2).entries()) {
    if (index) await viewer.getByRole("button", { name: "Next photo" }).click();
    const img = viewer.getByRole("img");
    await expect(img).toHaveAttribute("src", photo.url);
    await expect
      .poll(() => img.evaluate((node: HTMLImageElement) => node.naturalWidth))
      .toBeGreaterThan(0);
    await expect(
      viewer.getByRole("link", {
        name: "Photo source and credit: " + photo.attribution,
      }),
    ).toHaveAttribute("href", photo.source_url);
    await expect(
      viewer.getByRole("link", { name: /^Photo license:/ }),
    ).toHaveAttribute("href", photo.license_url);
    await expect(viewer.getByRole("heading").getByRole("link")).toHaveAttribute(
      "href",
      "/properties/" + photo.property_id,
    );
    expect(await img.evaluate((node) => getComputedStyle(node).objectFit)).toBe(
      "contain",
    );
  }
});
