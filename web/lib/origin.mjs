export function canForwardWrite(
  origin,
  site,
  host,
  protocol,
  configuredOrigin,
) {
  if (site === "cross-site") return false;
  if (!origin) return true;
  try {
    const parsed = new URL(origin);
    if (
      !["http:", "https:"].includes(parsed.protocol) ||
      parsed.origin !== origin
    )
      return false;
    const expected = configuredOrigin
      ? new URL(configuredOrigin).origin
      : protocol + "//" + host;
    return parsed.origin === expected;
  } catch {
    return false;
  }
}
