import test from "node:test";
import assert from "node:assert/strict";
import { canRateRelationship, safeSource } from "../lib/format.mjs";
import {
  resolveMode,
  contributionUrl,
  submissionPayload,
  propertyCategoryLabel,
  propertySearchContext,
  propertySearchUrl,
  propertyDraft,
} from "../lib/submissions.mjs";
function fields(extra = {}) {
  return new URLSearchParams({
    name: "  Acme  ",
    kind: "LLC",
    address: " 10 Main St ",
    city: "Test City",
    state: "NY",
    zip: "12345",
    role: "manager",
    details: "  Public record  ",
    ...extra,
  });
}
test("URL preserves only the chosen existing sides across authentication", () => {
  assert.equal(resolveMode("bogus", 7, 41), "link");
  assert.equal(resolveMode(undefined, 7, null), "add-rental");
  assert.equal(resolveMode(undefined, null, 41), "add-landlord");
  assert.equal(resolveMode("property", 7, 41), "property");
  assert.equal(
    contributionUrl("add-landlord", 7, 41),
    "/contribute?mode=add-landlord&property=41",
  );
  assert.equal(contributionUrl("both", 7, 41), "/contribute?mode=both");
});
for (const [mode, expected] of [
  ["landlord", { name: "Acme", kind: "LLC" }],
  [
    "property",
    { address: "10 Main St", city: "Test City", state: "NY", zip: "12345" },
  ],
  [
    "both",
    {
      name: "Acme",
      kind: "LLC",
      address: "10 Main St",
      city: "Test City",
      state: "NY",
      zip: "12345",
      role: "manager",
    },
  ],
  [
    "add-rental",
    {
      landlord_id: 7,
      address: "10 Main St",
      city: "Test City",
      state: "NY",
      zip: "12345",
      role: "manager",
    },
  ],
  [
    "add-landlord",
    { name: "Acme", kind: "LLC", property_id: 41, role: "manager" },
  ],
  ["link", { landlord_id: 7, property_id: 41, role: "manager" }],
])
  test("typed submission payload " + mode, () =>
    assert.deepEqual(submissionPayload(mode, fields(), 7, 41), {
      ...expected,
      details: "Public record",
    }),
  );
test("unselected existing records and missing relationship role prevent submission", () => {
  assert.throws(
    () => submissionPayload("add-rental", fields(), null, 41),
    /existing landlord/,
  );
  assert.throws(
    () => submissionPayload("add-landlord", fields(), 7, null),
    /existing rental/,
  );
  assert.throws(
    () => submissionPayload("link", fields({ role: "" }), 7, 41),
    /role/,
  );
});
test("property scores use consistent labels on the form and public averages", () => {
  assert.equal(propertyCategoryLabel("heating_cooling"), "Heating and cooling");
  assert.equal(propertyCategoryLabel("pests"), "Pest control");
});
test("approved public receipts open only the numbered submission page", () => {
  assert.equal(safeSource("/api/submissions/73"), "/submissions/73");
  for (const path of [
    "/api/submissions/73/edit",
    "/api/staff",
    "//offsite.test",
    "/api/submissions/0",
  ]) {
    assert.equal(safeSource(path), null);
  }
});
test("the API controls eligibility for submitted relationships", () => {
  assert.equal(
    canRateRelationship({
      role: "manager",
      verification: "submitted",
      reviewable: true,
    }),
    true,
  );
  assert.equal(
    canRateRelationship({ role: "manager", verification: "submitted" }),
    false,
  );
  assert.equal(
    canRateRelationship({
      role: "manager",
      verification: "verified",
      reviewable: false,
    }),
    false,
  );
});
test("a missing rental keeps its address or ZIP, selected state and a local search return", () => {
  const search = propertySearchContext({
    from: "property-search",
    q: " 12 Missing Lane ",
    state: "NY",
    next: "https://outside.example",
  });
  assert.deepEqual(propertyDraft(search), {
    address: "12 Missing Lane",
    city: "",
    state: "NY",
    zip: "",
  });
  assert.equal(
    propertySearchUrl(search),
    "/properties?q=12+Missing+Lane&state=NY",
  );
  assert.equal(
    contributionUrl("property", null, null, search),
    "/contribute?mode=property&from=property-search&q=12+Missing+Lane&state=NY",
  );
  assert.equal(propertyDraft({ q: "12345-6789" }).zip, "12345-6789");
  assert.equal(propertyDraft({ q: "Albany" }).city, "Albany");
  assert.equal(
    propertySearchContext({ from: "external", q: "test", state: "NY" }),
    null,
  );
  assert.equal(
    propertySearchContext({ from: "property-search", q: "a".repeat(181) }),
    null,
  );
  assert.equal(
    propertySearchContext({
      from: "property-search",
      q: "city",
      state: "//outside.example",
    }).state,
    "",
  );
});
