import test from "node:test";
import assert from "node:assert/strict";
import { creditedPhotos } from "../lib/photos.mjs";

const image = {
  url: "https://images.example.test/house.jpg",
  source_url: "https://publisher.example.test/building",
  license_url: "https://creativecommons.org/licenses/by/4.0/",
  license: "CC BY 4.0",
  attribution: "Test photographer",
};
test("photographs require source, license, safe image URL and creator credit", () => {
  const rejected = [
    { ...image, attribution: " " },
    { ...image, license: 2 },
    { ...image, source_url: "javascript:void(0)" },
    { ...image, url: "//external.test/photo.jpg" },
    { ...image, url: "/api/admin" },
    { ...image, url: "https://user:pass@example.test/house.jpg" },
    { ...image, license_url: "http://example.test/terms" },
  ];
  assert.deepEqual(creditedPhotos([image, ...rejected]), [image]);
  assert.deepEqual(creditedPhotos(null), []);
});
