import { states } from "./states.mjs";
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
export function propertySearchContext(params) {
  if (params?.from !== "property-search") return null;
  const q = typeof params.q === "string" ? params.q.trim() : "";
  if (Array.from(q).length > 180 || /[\u0000-\u001f\u007f]/.test(q))
    return null;
  const state =
    typeof params.state === "string" &&
    states.some(([, code]) => code === params.state)
      ? params.state
      : "";
  const has_photo = params.has_photo === "1" ? "1" : "";
  return q || state || has_photo ? { q, state, has_photo } : null;
}
export function propertySearchUrl(context) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(context || {}))
    if (["q", "state", "has_photo"].includes(key) && value)
      params.set(key, String(value));
  return "/properties" + (params.size ? "?" + params : "");
}
export function propertyDraft(context) {
  const q = context?.q || "",
    state = context?.state || "";
  if (/^\d{5}(?:-\d{4})?$/.test(q))
    return { address: "", city: "", state, zip: q };
  const street =
    /\d|\b(street|st|road|rd|avenue|ave|boulevard|blvd|lane|ln|drive|dr|place|pl|court|ct|way|terrace|ter)\.?$/i.test(
      q,
    );
  return {
    address: street ? q : "",
    city: street ? "" : Array.from(q).slice(0, 100).join(""),
    state,
    zip: "",
  };
}
/** @param {{q:string,state:string,has_photo:string} | null} [search] */
export function contributionUrl(mode, landlordId, propertyId, search = null) {
  const params = new URLSearchParams({ mode });
  if (landlordId && submissionModes[mode]?.landlord === "existing")
    params.set("landlord", String(landlordId));
  if (propertyId && submissionModes[mode]?.property === "existing")
    params.set("property", String(propertyId));
  if (search) {
    params.set("from", "property-search");
    for (const [key, value] of Object.entries(search))
      if (["q", "state", "has_photo"].includes(key) && value)
        params.set(key, value);
  }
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
  laundry: "Laundry facilities",
  parking: "Parking",
  elevators: "Elevators",
  internet: "Internet service",
  condition: "Property condition",
};
export function propertyCategoryLabel(category) {
  return propertyLabels[category] || String(category).replaceAll("_", " ");
}
