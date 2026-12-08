export function creditedPhotos(photos) {
  if (!Array.isArray(photos)) return [];
  return photos.filter(
    (photo) =>
      photo &&
      typeof photo.attribution === "string" &&
      photo.attribution.trim() &&
      typeof photo.license === "string" &&
      photo.license.trim() &&
      [photo.url, photo.source_url, photo.license_url].every((value, index) => {
        if (
          index === 0 &&
          typeof value === "string" &&
          /^\/api\/property-photos\/[1-9]\d*\/[\w-]+$/.test(value)
        )
          return true;
        try {
          const url = new URL(value);
          return url.protocol === "https:" && !url.username && !url.password;
        } catch {
          return false;
        }
      }),
  );
}
