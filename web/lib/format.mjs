export function ratingText(rating, count) {
  if (rating == null || !count) return "No reviews yet";
  return (
    Number(rating).toFixed(1) +
    " · " +
    count.toLocaleString("en-US") +
    (count === 1 ? " review" : " reviews")
  );
}
export function dateText(value) {
  if (!value || Number.isNaN(Date.parse(value))) return "Date unavailable";
  return new Intl.DateTimeFormat("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  }).format(new Date(value));
}
export function label(value) {
  const words = String(value || "").replaceAll("_", " ");
  return words ? words[0].toUpperCase() + words.slice(1) : "";
}
export function landlordKind(value) {
  return (
    {
      individual: "Individual landlord",
      corporation: "Corporation",
      LLC: "Limited liability company",
      "management organization": "Property management company",
      "housing authority": "Public housing authority",
    }[value] || label(value)
  );
}
export function displayLandlordName(name, kind) {
  if (kind !== "individual" || name !== name.toUpperCase()) return name;
  return name.toLowerCase().replace(/[\p{L}\p{M}]+/gu, word =>
    /^(ii|iii|iv|vi|vii|viii)$/.test(word)
      ? word.toUpperCase()
      : word.charAt(0).toUpperCase() + word.slice(1)
  );
}
export function canReview(profile) {
  return (
    profile.reviewable ??
    !["recorded owner", "leasing agent"].includes(profile.kind)
  );
}
export function safeNext(value) {
  if (
    typeof value !== "string" ||
    !value.startsWith("/") ||
    /[\\\u0000-\u001F]/.test(value) ||
    value.startsWith("//")
  )
    return "/";
  return value;
}
export function safeSource(value) {
  if (typeof value === "string" && /^\/api\/submissions\/[1-9]\d*$/.test(value))
    return value.slice(4);
  try {
    const u = new URL(value);
    return u.protocol === "https:" || u.protocol === "http:" ? u.href : null;
  } catch {
    return null;
  }
}
export function canRateRelationship(r) {
  return (
    r.reviewable ??
    (["documented", "verified"].includes(r.verification) &&
      ["owner", "manager", "landlord", "housing authority"].includes(r.role))
  );
}
export function discoverUrl({
  q = "",
  state = "",
  cursor = "",
  group = "",
  review = false,
  lat = "",
  lon = "",
  radius_km = "",
  area = "",
  search = "",
  has_photo = "",
  match = "",
} = {}) {
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries({
    q,
    state,
    group,
    cursor,
    lat,
    lon,
    radius_km,
    area: lat && lon ? area : "",
    search: ["address", "landlord"].includes(search) ? search : "",
    has_photo: has_photo === "1" ? "1" : "",
      match: search === "address" && match === "contains" ? "contains" : "",
  }))
    if (String(v).trim()) params.set(k, String(v).trim());
  if (review) params.set("review", "1");
  return "/discover" + (params.size ? "?" + params : "");
}
