// Read only. Verify the public anonymous search and one current rental detail.
// Never print or persist full responses, browser state or applicant fields.
import assert from "node:assert/strict";
import { chromium } from "@playwright/test";

const site = "https://housingconnect.nyc.gov/PublicWeb/";
const api = "https://a806-housingconnectapi.nyc.gov/HPDPublicAPI/api/Lottery/";
const browser = await chromium.launch({ channel: process.env.PLAYWRIGHT_CHANNEL || "chrome" });
try {
  const page = await browser.newPage();
  async function visit(path, expected, method) {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.url() === api + expected && r.request().method() === method),
      page.goto(site + path, { waitUntil: "domcontentloaded" }),
    ]);
    assert.equal(response.status(), 200);
    return response.json();
  }
  const { rentals } = await visit("search-lotteries", "SearchLotteries", "POST");
  assert.ok(Array.isArray(rentals) && rentals.length, "No public rental advertisements to verify");
  assert.ok(rentals.every(item => item.propertyTypeId === 2 && Number.isSafeInteger(item.lotteryId)));
  const selected = rentals.find(item => String(item.lotteryId) === process.argv[2]) ??
    (!process.argv[2] && rentals.filter(item => item.markers?.some(m => m.state === "NY"))
      .sort((a, b) => b.lotteryEndDate.localeCompare(a.lotteryEndDate))[0]);
  assert.ok(selected, "No matching active NY rental lottery");
  const id = selected.lotteryId;
  const ad = await visit("details/" + id, "GetLotteryAdvertisement?lotteryId=" + id, "GET");
  assert.equal(ad.lotteryId, id);
  assert.equal(ad.propertyTypeId, 2);
  assert.equal(ad.endDate, selected.lotteryEndDate);
  const facts = ad.lotteryBuildings.filter(b => b.state === "NY").map(b => {
    const units = ad.units.filter(u => u.address === b.address && u.city === b.city &&
      u.actualRent > 0 && !u.estimatedSalePrice);
    return { address: b.address, city: b.city, zip: b.zip,
      rents: [...new Set(units.map(u => u.actualRent))].sort((a, b) => a - b) };
  });
  assert.ok(facts.some(b => b.rents.length), "No address-specific monthly rents");
  console.log(JSON.stringify({ publicRentalLotteries: new Set(rentals.map(r => r.lotteryId)).size,
    url: site + "details/" + id, deadline: ad.endDate.slice(0, 10), facts }, null, 2));
} finally {
  await browser.close();
}
