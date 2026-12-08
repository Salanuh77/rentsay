import { expect, test } from "@playwright/test";

test("Seattle housing amenities, tenant ratings and landlord reviews identify the same rental", async ({
  page,
  request,
}, info) => {
  const query = new URLSearchParams({ q: "14396 30th Ave NE", state: "WA" });
  const search = await request.get("/api/properties?" + query);
  expect(search.ok()).toBeTruthy();
  const match = (await search.json()).items.find(
    (p: { address: string; city: string; zip: string }) =>
      p.address.toLowerCase() === "14396 30th ave ne" &&
      p.city.toLowerCase() === "seattle" &&
      p.zip === "98125",
  );
  expect(match, "Jackson Park House exact address").toBeTruthy();
  const record = await request.get("/api/properties/" + match.id);
  expect(record.ok()).toBeTruthy();
  const property = await record.json();
  const source =
    "https://www.seattlehousing.org/housing/sha-housing/property/jackson-park-house";
  const official = property.amenity_facts.filter(
    (f: { source_url: string }) => f.source_url === source,
  );
  expect(official.map((f: { category: string }) => f.category).sort()).toEqual([
    "accessibility",
    "elevators",
    "laundry",
    "parking",
  ]);
  const landlord = property.relationships.find(
    (r: { name: string; role: string }) =>
      r.name === "Seattle Housing Authority" && r.role === "housing authority",
  );
  expect(landlord).toBeTruthy();
  const cdp = await page.context().newCDPSession(page);
  const { product: browserVersion } = await cdp.send("Browser.getVersion");
  await Promise.all([cdp.send("Runtime.enable"), cdp.send("Network.enable")]);
  const serverErrors: string[] = [];
  const origin = new URL(record.url()).origin;
  cdp.on("Network.responseReceived", ({ response }) => {
    const url = new URL(response.url);
    if (url.origin === origin && response.status >= 500)
      serverErrors.push(response.status + " " + url.pathname);
  });
  const exceptions: string[] = [];
  cdp.on("Runtime.exceptionThrown", ({ exceptionDetails }) =>
    exceptions.push(exceptionDetails.text),
  );
  await page.goto("/properties/" + match.id);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    match.address,
  );
  const facts = page.locator("#amenities");
  await facts.scrollIntoViewIfNeeded();
  for (const f of official)
    await expect(facts.getByText(f.detail, { exact: true })).toBeVisible();
  await expect(
    facts.getByRole("link", { name: "Seattle Housing Authority", exact: true }),
  ).toHaveCount(4);
  await facts.screenshot({
    path: info.outputPath("jackson-park-house-amenities.png"),
  });
  await facts.getByRole("link", { name: "See tenant ratings" }).click();
  await expect(
    page.getByRole("heading", { name: "Property ratings" }),
  ).toBeInViewport();
  await page
    .locator("#ownership")
    .getByRole("link", { name: "Seattle Housing Authority", exact: true })
    .first()
    .click();
  await expect(page).toHaveURL(
    new RegExp("/landlords/" + landlord.landlord_id + "(?:[?#]|$)"),
  );
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Seattle Housing Authority",
  );
  await page
    .locator(".profileTabs")
    .getByRole("link", { name: "Tenant reviews" })
    .click();
  await expect(page.locator("#reviews h2")).toBeInViewport();
  expect(
    await page.locator("#reviews").evaluate((el) => {
      const portfolio = document.getElementById("portfolio");
      return (
        !!portfolio &&
        Boolean(
          portfolio.compareDocumentPosition(el) &
            Node.DOCUMENT_POSITION_FOLLOWING,
        )
      );
    }),
  ).toBe(true);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  expect(exceptions).toEqual([]);
  expect(serverErrors).toEqual([]);
  await info.attach("public-rental-verification", {
    contentType: "application/json",
    body: JSON.stringify({
      browserVersion,
      property: "/properties/" + match.id,
      landlord: "/landlords/" + landlord.landlord_id,
      source,
      officialAmenities: official.length,
      publishedPropertyReviews: property.tenant_reviews?.length || 0,
      renderedLandlordReviews: await page.locator("#reviews article").count(),
      viewport: page.viewportSize(),
      runtimeExceptions: exceptions.length,
      serverErrors: serverErrors.length,
    }),
  });
});
