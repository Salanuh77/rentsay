import { createHash } from "node:crypto";
import { expect, test, type Locator, type Page } from "@playwright/test";

// The Maps browser key travels in the image request. Keep request traces and media off disk.
test.use({ trace: "off", video: "off", screenshot: "off" });

type Property = {
  id: number;
  address: string;
  city: string;
  state: string;
  zip?: string;
  lat?: number | null;
  lon?: number | null;
};
type DirectoryEntry = {
  id: number;
  representative_property: Property | null;
  photo_property?: Property & { photos: { url: string }[] };
};

const location = (p: Property) =>
  [p.address, p.city, p.state, p.zip, "USA"].filter(Boolean).join(", ");

async function limitStreetRequests(page: Page, properties: Property[]) {
  const locations = new Set(properties.map(location));
  await page.route(
    "https://maps.googleapis.com/maps/api/streetview?**",
    (route) =>
      locations.has(
        new URL(route.request().url()).searchParams.get("location") || "",
      )
        ? route.continue()
        : route.abort("blockedbyclient"),
  );
}

// Compare decoded images in memory. Retain only hashes, never a Google image or its request URL in the report.
function trackImages(page: Page) {
  const fingerprints = new Map<string, Promise<string | null>>();
  const attemptedGoogle = new Set<string>();
  page.on("request", (req) => {
    const url = new URL(req.url());
    if (
      url.hostname === "maps.googleapis.com" &&
      url.pathname === "/maps/api/streetview"
    ) {
      attemptedGoogle.add(url.searchParams.get("location") || "");
    }
  });
  page.on("response", (res) => {
    if (res.ok() && res.request().resourceType() === "image") {
      fingerprints.set(
        res.url(),
        res
          .body()
          .then((body) => createHash("sha256").update(body).digest("hex"))
          .catch(() => null),
      );
    }
  });
  return { fingerprints, attemptedGoogle };
}

async function confirmImage(
  figure: Locator,
  property: Property,
  images: ReturnType<typeof trackImages>,
  exact?: string,
) {
  await figure.scrollIntoViewIfNeeded();
  const img = figure.getByRole("img");
  await expect
    .poll(
      async () =>
        (await img.count()) === 1 &&
        (await img.evaluate(
          (node: HTMLImageElement) => node.complete && node.naturalWidth > 1,
        )),
    )
    .toBe(true);
  const url = new URL(
    await img.evaluate((node: HTMLImageElement) => node.currentSrc),
  );
  const provider = url.hostname;
  if (provider === "maps.googleapis.com") {
    expect(url.pathname).toBe("/maps/api/streetview");
    expect(url.searchParams.get("location")).toBe(location(property));
    expect(url.searchParams.get("return_error_code")).toBe("true");
    expect(url.searchParams.get("source")).toBe("outdoor");
    await expect(figure).toContainText("Street View near");
    await expect(figure).toContainText("Google Maps");
  } else if (provider === "imagery.nationalmap.gov") {
    expect(
      images.attemptedGoogle.has(location(property)),
      "Street View was requested first for this rental",
    ).toBe(true);
    const bbox = url.searchParams.get("bbox")!.split(",").map(Number);
    expect((bbox[0] + bbox[2]) / 2).toBeCloseTo(property.lon!, 5);
    expect((bbox[1] + bbox[3]) / 2).toBeCloseTo(property.lat!, 5);
    await expect(figure).toContainText("Aerial view");
    await expect(figure).toContainText("USDA NAIP");
  } else {
    expect(exact, "Unexpected image publisher").toBeTruthy();
    // Commons publishes a different size in the directory than in the full album.
    expect(url.hostname + url.pathname.replace(/\/\d+px-/, "/SIZE-")).toBe(
      new URL(exact!).hostname +
        new URL(exact!).pathname.replace(/\/\d+px-/, "/SIZE-"),
    );
    await expect(figure).toContainText("Building photo");
  }
  const digest = await images.fingerprints.get(url.href);
  expect(Boolean(digest), "Received an actual image body").toBe(true);
  test.info().annotations.push({
    type: "Decoded rental image",
    description: `${property.address} · ${property.city}, ${property.state} · ${provider}`,
  });
  return digest;
}

test("the first three New York landlords show distinct rental images linked to documented addresses", async ({
  page,
  request,
}) => {
  const directory = await request.get("/api/landlords?state=NY&limit=3");
  expect(directory.ok()).toBe(true);
  const { items } = (await directory.json()) as { items: DirectoryEntry[] };
  expect(items.length).toBe(3);
  await limitStreetRequests(
    page,
    items.flatMap(
      (entry) => entry.photo_property || entry.representative_property || [],
    ),
  );
  const images = trackImages(page);
  await page.goto("/discover?state=NY", { waitUntil: "domcontentloaded" });
  const rows = page.locator(".resultList article");
  await expect(rows.first()).toBeVisible();
  expect(
    await rows.getByRole("figure", { name: "Rental property image" }).count(),
  ).toBe(await rows.count());
  const properties = new Set<number>(),
    digests = new Set();
  for (const [i, entry] of items.entries()) {
    const p = entry.photo_property || entry.representative_property;
    expect(p, "Eligible current rental or credited matched photo").toBeTruthy();
    properties.add(p!.id);
    const detail = await request.get("/api/properties/" + p!.id);
    expect(detail.ok()).toBe(true);
    const record = await detail.json();
    expect(record.address).toBe(p!.address);
    expect(
      record.relationships.some(
        (r: { landlord_id: number }) => r.landlord_id === entry.id,
      ),
    ).toBe(true);
    const row = rows.nth(i);
    await expect(row.locator(".resultCard")).toHaveAttribute(
      "href",
      new RegExp("^/landlords/" + entry.id + "[?]"),
    );
    await expect(
      row.getByRole("link", { name: p!.address, exact: true }),
    ).toHaveAttribute("href", "/properties/" + p!.id);
    const figure = row.getByRole("figure", { name: "Rental property image" });
    await expect(figure.locator("a.photoFrame")).toHaveAttribute(
      "href",
      "/properties/" + p!.id,
    );
    digests.add(
      await confirmImage(
        figure,
        p!,
        images,
        entry.photo_property?.photos[0]?.url,
      ),
    );
  }
  expect(
    properties.size,
    "Each landlord row leads to a distinct documented property",
  ).toBe(3);
  expect(digests.size, "Three visually distinct publisher assets").toBe(3);
});

test("a Louisville address search opens the Kentucky rental and its labeled street imagery", async ({
  page,
  request,
}) => {
  const address = "1516 S 12th St";
  const result = await request.get("/api/properties", {
    params: { state: "KY", q: address, limit: 8 },
  });
  const data = (await result.json()) as { items: Property[] };
  const property = data.items.find(
    (p) =>
      p.address.toLowerCase() === address.toLowerCase() &&
      p.city.toLowerCase() === "louisville",
  );
  expect(property).toBeTruthy();
  await limitStreetRequests(page, [property!]);
  const images = trackImages(page);
  await page.goto(
    "/discover?" +
      new URLSearchParams({ search: "address", q: address, state: "KY" }),
    { waitUntil: "domcontentloaded" },
  );
  const figure = page.locator("#directory-results figure").filter({
    has: page.locator(`a[href="/properties/${property!.id}"]`),
  });
  await confirmImage(figure, property!, images);
  await figure.locator("a.photoFrame").click();
  await expect(
    page.getByRole("heading", { level: 1, name: property!.address }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Open address in Google Maps" }),
  ).toBeVisible();
});
