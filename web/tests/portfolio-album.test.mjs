import test from "node:test";
import assert from "node:assert/strict";
import {
  addressGroups,
  albumItems,
  albumScope,
  thumbnailURL,
} from "../lib/portfolio-album.mjs";

test("address index keeps independent buildings and every angle", () => {
  const rows = [
    { property_id: 1, address: "Main" },
    { property_id: 2, address: "Main" },
    { property_id: 1, address: "Main" },
  ];
  assert.deepEqual(
    addressGroups(rows).map((g) => [g.property.property_id, g.indices]),
    [
      [1, [0, 2]],
      [2, [1]],
    ],
  );
});
test("only attributable photographs and usable mapped locations reach their respective views", () => {
  const p = {
    id: 1,
    property_id: 2,
    address: "1 Main St",
    attribution: "Photographer",
    license: "CC BY",
    url: "https://example.org/a",
    source_url: "https://example.org/b",
    license_url: "https://example.org/c",
  };
  assert.deepEqual(albumItems([p, { ...p, attribution: "" }], "photos"), [p]);
  const m = { id: 5, property_id: 5, address: "2 Main St", lat: 35, lon: -117 };
  assert.deepEqual(
    albumItems(
      [p, m, { ...m, lon: null }, { ...m, lat: 99 }],
      "mapped-properties",
    ),
    [m],
  );
  assert.equal(albumScope("all"), "all");
  assert.equal(albumScope("invalid"), "all");
  assert.equal(albumScope("historical"), "historical");
});
test("Commons thumbnails use a small published size without modifying other publisher URLs", () => {
  const u =
    "https://thumb.wikimedia.org/wikipedia/commons/thumb/a/ab/Photo.JPG/960px-Photo.JPG";
  assert.equal(thumbnailURL(u), u.replace("960px", "250px"));
  assert.equal(
    thumbnailURL("/api/property-photos/41/fixture"),
    "/api/property-photos/41/fixture",
  );
  assert.equal(
    thumbnailURL("https://example.org/960px-a"),
    "https://example.org/960px-a",
  );
});
