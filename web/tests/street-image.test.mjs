import test from "node:test";
import assert from "node:assert/strict";
import { streetImageURL } from "../lib/street-image.mjs";
import { aerialImageURL } from "../lib/aerial.mjs";

const property = {
  address: "20 Example Street",
  city: "Louisville",
  state: "KY",
  zip: "40202",
};

test("a rental address without coordinates can request a bounded outdoor Street View", () => {
  const url = new URL(streetImageURL(property, "test", true));
  assert.equal(
    url.origin + url.pathname,
    "https://maps.googleapis.com/maps/api/streetview",
  );
  assert.equal(
    url.searchParams.get("location"),
    "20 Example Street, Louisville, KY, 40202, USA",
  );
  assert.equal(url.searchParams.get("size"), "144x100");
  assert.equal(url.searchParams.get("return_error_code"), "true");
  assert.equal(url.searchParams.get("source"), "outdoor");
  assert.equal(url.searchParams.get("radius"), "45");
});

test("mailing addresses and missing locations cannot request building imagery", () => {
  for (const address of [
    "PO Box 123",
    "P.O. Box 10",
    "Post Office Drawer 5",
    "Private Mailbox 1",
    "123 High St PMB 127",
    "c/o Real Estate Co.",
  ]) {
    assert.equal(
      streetImageURL({ ...property, address, lat: 38.2, lon: -85.8 }, "test"),
      null,
    );
  }
  assert.equal(
    streetImageURL({ ...property, mailing_only: true }, "test"),
    null,
  );
  assert.equal(
    streetImageURL({ ...property, address: "", lat: null, lon: null }, "test"),
    null,
  );
  assert.equal(streetImageURL(property, ""), null);
});

test("mapped properties with no street address can use their recorded point", () => {
  const point = { state: "KY", lat: 38.2, lon: -85.8 };
  assert.equal(
    new URL(streetImageURL(point, "test")).searchParams.get("location"),
    "38.2,-85.8",
  );
  assert.equal(
    new URL(aerialImageURL(point, true)).searchParams.get("size"),
    "192,108",
  );
  assert.equal(streetImageURL({ ...point, lat: 98 }, "test"), null);
});
