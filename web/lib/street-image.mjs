export function streetImageURL(property, key, thumbnail = false) {
  if (
    !key ||
    !property ||
    property.mailing_only ||
    property.address_type === "mailing"
  )
    return null;
  const address = property.address?.trim();
  if (
    address &&
    /\b(?:p\.?\s*o\.?\s*(?:box|drawer)|post\s+office\s+(?:box|drawer)|private\s+mailbox|pmb\s*#?\s*\d+|in\s+care\s+of|c\s*\/\s*o)\b/i.test(
      address,
    )
  )
    return null;
  const hasPoint =
    Number.isFinite(property.lat) &&
    Number.isFinite(property.lon) &&
    Math.abs(property.lat) <= 90 &&
    Math.abs(property.lon) <= 180 &&
    (property.lat !== 0 || property.lon !== 0);
  let location;
  if (address && property.city && property.state) {
    location = [address, property.city, property.state, property.zip, "USA"]
      .filter(Boolean)
      .join(", ");
  } else if (hasPoint) {
    location = property.lat + "," + property.lon;
  } else {
    return null;
  }
  const params = new URLSearchParams({
    size: thumbnail ? "144x100" : "320x220",
    location,
    source: "outdoor",
    radius: "45",
    return_error_code: "true",
    key,
  });
  return "https://maps.googleapis.com/maps/api/streetview?" + params;
}
