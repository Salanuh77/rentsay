export const submissionModes = {
  landlord: { label: "New landlord", landlord: "new", property: "omit" },
  property: { label: "New rental property", landlord: "omit", property: "new" },
  both: {
    label: "New landlord and new property",
    landlord: "new",
    property: "new",
  },
  "add-rental": {
    label: "New property for an existing landlord",
    landlord: "existing",
    property: "new",
  },
  "add-landlord": {
    label: "New landlord for an existing property",
    landlord: "new",
    property: "existing",
  },
  link: {
    label: "Relationship between existing records",
    landlord: "existing",
    property: "existing",
  },
};
export function resolveMode(value, landlordId, propertyId) {
  if (Object.hasOwn(submissionModes, value)) return value;
  if (landlordId && propertyId) return "link";
  return landlordId ? "add-rental" : propertyId ? "add-landlord" : "landlord";
}
export function contributionUrl(mode, landlordId, propertyId) {
  const params = new URLSearchParams({ mode });
  if (landlordId && submissionModes[mode]?.landlord === "existing")
    params.set("landlord", String(landlordId));
  if (propertyId && submissionModes[mode]?.property === "existing")
    params.set("property", String(propertyId));
  return "/contribute?" + params;
}
export function submissionPayload(mode, fields, landlordId, propertyId) {
  const shape = submissionModes[mode];
  if (!shape) throw Error("Choose a contribution type.");
  const payload = {};
  const value = (name) => String(fields.get(name) || "").trim();
  if (shape.landlord === "new") {
    payload.name = value("name");
    payload.kind = value("kind");
  }
  if (shape.landlord === "existing") {
    if (!landlordId)
      throw Error("Choose an existing landlord from the search results.");
    payload.landlord_id = landlordId;
  }
  if (shape.property === "new") {
    for (const key of ["address", "city", "state", "zip"])
      payload[key] = value(key);
  }
  if (shape.property === "existing") {
    if (!propertyId)
      throw Error("Choose an existing rental from the search results.");
    payload.property_id = propertyId;
  }
  if (shape.landlord !== "omit" && shape.property !== "omit") {
    if (!value("role"))
      throw Error("Choose the landlord’s role at the rental property.");
    payload.role = value("role");
  }
  if (value("source_url")) payload.source_url = value("source_url");
  if (value("details")) payload.details = value("details");
  return payload;
}
const propertyLabels = {
  noise: "Noise levels",
  pests: "Pest control",
  heating_cooling: "Heating and cooling",
  plumbing: "Plumbing",
  safety: "Safety",
  common_areas: "Common areas",
  accessibility: "Accessibility",
  condition: "Property condition",
};
export function propertyCategoryLabel(category) {
  return propertyLabels[category] || String(category).replaceAll("_", " ");
}
