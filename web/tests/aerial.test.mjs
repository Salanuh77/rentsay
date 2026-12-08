import test from "node:test";
import assert from "node:assert/strict";
import { aerialImageURL } from "../lib/aerial.mjs";

test("an Oakland record requests a true-color crop centered on its recorded location", () => {
  const point = { state: "CA", lat: 37.804782, lon: -122.266673 };
  const url = new URL(aerialImageURL(point));
  assert.equal(url.hostname, "imagery.nationalmap.gov");
  assert.equal(url.searchParams.get("bandIds"), "0,1,2");
  const [west, south, east, north] = url.searchParams.get("bbox").split(",").map(Number);
  assert.ok(Math.abs((east + west) / 2 - point.lon) < 0.000001);
  assert.ok(Math.abs((north + south) / 2 - point.lat) < 0.000001);
});

test("no aerial crop is offered without continental coverage and finite coordinates", () => {
  for (const location of [{ state: "AK", lat: 61, lon: -149 }, { state: "HI", lat: 21, lon: -158 },
    { state: "CA", lat: null, lon: null }, { state: "CA", lat: 0, lon: 0 }, { state: "MN", lat: 45, lon: NaN }]) {
    assert.equal(aerialImageURL(location), null);
  }
});
