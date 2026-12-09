// Read-only release check. Compare each server-rendered rental row with its
// source URL, address and dated directory relationships from the public API.
import assert from "node:assert/strict";
import { chromium } from "@playwright/test";

const origin = new URL(process.argv[2] || "https://rentsay.com").origin;
const browser = await chromium.launch({ channel: process.env.PLAYWRIGHT_CHANNEL || "chrome", headless: !process.env.HEADED });
try {
  const page = await browser.newPage({ baseURL: origin });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Network.enable");
  const failures = [];
  cdp.on("Network.responseReceived", ({ response }) => {
    if (response.url.startsWith(origin + "/") && response.status >= 500) failures.push(response.status);
  });
  page.on("pageerror", error => failures.push(error.message));
  for (const state of ["MA", "NY"]) {
    const ids = new Set(), links = new Set(), cities = new Set(), kinds = {}, landlordIDs = new Set();
    let offset = 0, total, linked = 0, priced = 0;
    do {
      const query = new URLSearchParams({ state, offset: String(offset) });
      const response = await page.request.get("/api/rentals?" + query);
      assert.equal(response.status(), 200);
      const result = await response.json();
      total ??= result.total;
      assert.equal(result.total, total, "Inventory changed during verification. Run again.");
      assert.ok(total > 0, "No results for " + state);
      const html = await page.goto("/rentals?" + query, { waitUntil: "domcontentloaded" });
      assert.equal(html.status(), 200);
      const rows = await page.locator("main article").evaluateAll(articles => articles.map(article => ({
        heading: article.querySelector("h2")?.textContent.trim(),
        rents: Array.from(article.querySelectorAll("li"), li => li.textContent.match(/\$[\d,.]+ \/ month/)?.[0]).filter(Boolean),
        source: article.querySelector("small a")?.href,
        property: article.querySelector('h2 a[href^="/properties/"]')?.pathname,
        roles: Array.from(article.querySelectorAll('a[href^="/landlords/"]'), a => a.pathname).sort(),
      })));
      assert.equal(rows.length, result.items.length);
      for (const [index, item] of result.items.entries()) {
        assert.equal(item.state, state);
        assert.ok(!ids.has(item.id), "Duplicate application address " + item.id);
        ids.add(item.id);
        links.add(item.url);
        cities.add(item.city);
        kinds[item.kind] = (kinds[item.kind] || 0) + 1;
        if (item.landlords.length) linked++;
        if (item.units.some(unit => unit.monthly_usd_cents > 0)) priced++;
        if (!item.property_id) assert.equal(item.landlords.length, 0);
        const row = rows[index];
        assert.equal(row.heading, item.address || item.city + ", " + state);
        assert.equal(row.source, new URL(item.url).href);
        const prices = item.units.map(unit => unit.monthly_usd_cents).filter(cents => cents > 0)
          .map(cents => (cents / 100).toLocaleString("en-US", {
            style: "currency", currency: "USD", minimumFractionDigits: cents % 100 ? 2 : 0,
          }) + " / month");
        assert.deepEqual(new Set(row.rents), new Set(prices));
        assert.equal(row.property, item.property_id ? "/properties/" + item.property_id : undefined);
        assert.deepEqual(row.roles, item.landlords.map(l => "/landlords/" + l.id).sort());
        for (const person of item.landlords) landlordIDs.add(person.id);
      }
      assert.ok(result.next_offset === null || result.next_offset > offset);
      offset = result.next_offset;
    } while (offset !== null);
    assert.equal(ids.size, total);
    console.log(JSON.stringify({ state, total, publisherLinks: links.size, cities: cities.size, kinds, priced, linked, distinctLandlords: landlordIDs.size }));
  }
  assert.deepEqual(failures, []);
} finally {
  await browser.close();
}
