import test from "node:test";
import assert from "node:assert/strict";
import {
  safeNext,
  safeSource,
  ratingText,
  dateText,
  discoverUrl,
  displayLandlordName,
  label,
} from "../lib/format.mjs";
import { states, stateName } from "../lib/states.mjs";
import { canForwardWrite } from "../lib/origin.mjs";
test("directory display names preserve company spelling, mixed-case names and generational suffixes", () => {
  assert.equal(
    displayLandlordName("DOROTHEE S KING", "individual"),
    "Dorothee S King",
  );
  assert.equal(
    displayLandlordName("ALICE O’NEIL III", "individual"),
    "Alice O’Neil III",
  );
  assert.equal(displayLandlordName("Ana McKay", "individual"), "Ana McKay");
  assert.equal(displayLandlordName("LLC ONE", "LLC"), "LLC ONE");
});
test("coverage indexes all 50 distinct states, postal codes and FIPS codes", () => {
  assert.equal(states.length, 50);
  for (const k of [0, 1, 2])
    assert.equal(new Set(states.map((s) => s[k])).size, 50);
  assert.equal(stateName("AK"), "Alaska");
  assert.equal(stateName("HI"), "Hawaii");
});
test("rating always includes a denominator", () => {
  assert.equal(ratingText(null, 0), "No reviews yet");
  assert.equal(ratingText(4, 0), "No reviews yet");
  assert.equal(ratingText(4, 1), "4.0 · 1 review");
  assert.equal(ratingText(4.46, 2350), "4.5 · 2,350 reviews");
});
for (const [input, expected] of [
  [null, "/"],
  ["https://elsewhere.test", "/"],
  ["//elsewhere.test", "/"],
  ["/\\elsewhere.test", "/"],
  ["/landlords/17/review", "/landlords/17/review"],
  ["/requests?kind=profile", "/requests?kind=profile"],
])
  test("account return path " + String(input), () =>
    assert.equal(safeNext(input), expected),
  );
test("source links require HTTP or HTTPS", () => {
  assert.equal(safeSource("javascript:alert(1)"), null);
  assert.equal(safeSource("/local"), null);
  assert.equal(safeSource("https://hud.gov/"), "https://hud.gov/");
});
test("discovery preserves jurisdiction, query, cursor and mode separately", () => {
  const u = new URL(
    discoverUrl({
      q: " Linden & Pine ",
      state: "NY",
      cursor: "12",
      review: true,
      lat: "40",
      lon: "-73",
      radius_km: "5",
    }),
    "https://example.test",
  );
  assert.deepEqual(Object.fromEntries(u.searchParams), {
    q: "Linden & Pine",
    state: "NY",
    cursor: "12",
    review: "1",
    lat: "40",
    lon: "-73",
    radius_km: "5",
  });
  assert.equal(discoverUrl(), "/discover");
});
test("calendar dates use UTC for publisher evidence", () => {
  assert.equal(dateText("2020-02-01"), "Feb 1, 2020");
  assert.equal(dateText(null), "Date unavailable");
  assert.equal(dateText("invalid"), "Date unavailable");
});
test("review category slugs become labels", () =>
  assert.equal(label("lease_transparency"), "Lease transparency"));
for (const [origin, site, result] of [
  ["https://atlas.test", "same-origin", true],
  ["https://atlas.test:8443", "same-origin", false],
  ["http://atlas.test", "same-origin", false],
  ["https://atlas.test/path", "same-origin", false],
  ["https://a@atlas.test", "same-origin", false],
  ["null", "same-origin", false],
  ["https://atlas.test", "cross-site", false],
  [null, "cross-site", false],
  [null, null, true],
])
  test("private API proxy validates " + origin + " from " + site, () =>
    assert.equal(
      canForwardWrite(origin, site, "atlas.test", "https:", undefined),
      result,
    ),
  );
test("configured external origin can differ from the internal proxy host", () =>
  assert.equal(
    canForwardWrite(
      "https://atlas.test",
      "same-origin",
      "web:3000",
      "http:",
      "https://atlas.test/",
    ),
    true,
  ));
