// Check the response rendered by the City's own public rental search. The
// original payload lives only in memory. Logs and artifacts contain counts.
import assert from "node:assert/strict";
import { chromium } from "@playwright/test";

const search = "https://www.boston.gov/metrolist/search";
const feed = "https://www.boston.gov/metrolist/api/v1/developments";
const origin = process.argv[2];
const today = new Intl.DateTimeFormat("sv-SE", {
  timeZone: "America/New_York",
}).format(new Date());

function publicApplications(rows) {
  const result = new Map();
  for (const row of rows) {
    if (row.offer !== "rent" || row.listingDate.slice(0, 10) > today ||
        (row.applicationDueDate && row.applicationDueDate < today)) continue;
    const app = {
      id: row.id,
      kind: row.assignment,
      url: search + "/housing/" + row.slug + "/?type=rent&assignment=" + row.assignment,
      listed_on: row.listingDate.slice(0, 10),
      deadline: row.applicationDueDate || null,
      income_restricted: row.incomeRestricted,
      units: row.units.map((unit) => ({
        bedrooms: unit.bedrooms,
        monthly_usd_cents: unit.price == null ? null : unit.price * 100,
        ami_percent: unit.amiQualification,
      })),
    };
    assert.ok(row.units.every((unit) => unit.priceRate === "monthly"));
    if (result.has(row.id)) assert.deepEqual(result.get(row.id), app);
    result.set(row.id, app);
  }
  return result;
}

async function verifyDirectory(request, expected) {
  let cursor = 0;
  let linked = 0;
  let roles = 0;
  const found = new Set();
  do {
    const target = new URL("/api/metrolist", origin);
    target.searchParams.set("limit", "50");
    target.searchParams.set("cursor", String(cursor));
    const response = await request.get(target.href);
    assert.equal(response.status(), 200);
    const { items, next_cursor } = await response.json();
    for (const row of items) {
      assert.ok(row.address && row.city && row.state === "MA");
      if (row.id === null) {
        assert.deepEqual(row.landlords, []);
        assert.equal(row.metrolist_opportunities.length, 1);
      } else {
        assert.ok(Number.isSafeInteger(row.id) && row.id > 0);
        linked++;
      }
      roles += row.landlords.length;
      for (const { checked_at, ...app } of row.metrolist_opportunities) {
        assert.ok(Number.isFinite(Date.parse(checked_at)));
        assert.ok(!found.has(app.id), "Repeated Metrolist ID in the directory");
        assert.deepEqual(app, expected.get(app.id), "City and directory disagree for " + app.id);
        found.add(app.id);
      }
    }
    assert.ok(next_cursor === null || (next_cursor > cursor && next_cursor <= 5000));
    cursor = next_cursor;
  } while (cursor !== null);
  assert.equal(found.size, expected.size, "Directory coverage differs from the current City listing snapshot");
  return { compared: found.size, linked, roles };
}

const browser = await chromium.launch({ channel: process.env.PLAYWRIGHT_CHANNEL || "chrome" });
try {
  const page = await browser.newPage({ acceptDownloads: false, serviceWorkers: "block" });
  const pending = page.waitForResponse((r) => r.url().split("?")[0] === feed);
  await page.goto(search, { waitUntil: "domcontentloaded" });
  const response = await pending;
  assert.equal(response.status(), 200);
  const rows = await response.json();
  const apps = publicApplications(rows);
  assert.ok(apps.size > 0);
  const links = page.locator('a[href*="/metrolist/search/housing/"]');
  await links.first().waitFor({ state: "attached" });
  const rendered = new Set(await links.evaluateAll((nodes) => nodes.map((a) => a.href)));
  const counts = { first: 0, lottery: 0, waitlist: 0 };
  for (const app of apps.values()) {
    assert.ok(rendered.has(app.url), "Missing City application link for " + app.id);
    assert.ok(Object.hasOwn(counts, app.kind));
    counts[app.kind]++;
  }
  const directory = origin ? await verifyDirectory(page.request, apps) : undefined;
  console.log(JSON.stringify({ today, source: rows.length, applications: apps.size, counts, directory }));
} finally {
  await browser.close();
}
