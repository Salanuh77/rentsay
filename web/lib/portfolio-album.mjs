import { creditedPhotos } from "./photos.mjs";

export function albumScope(value) {
  return value === "current" || value === "historical" ? value : "all";
}

export function albumItems(rows, mode) {
  const list = Array.isArray(rows) ? rows : [];
  return (mode === "photos" ? creditedPhotos(list) : list).filter(
    (row) =>
      row &&
      Number.isSafeInteger(row.property_id) &&
      row.property_id > 0 &&
      Number.isSafeInteger(row.id) &&
      row.id > 0 &&
      row.address &&
      (mode === "photos" ||
        (Number.isFinite(row.lat) &&
          Number.isFinite(row.lon) &&
          Math.abs(row.lat) <= 90 &&
          Math.abs(row.lon) <= 180)),
  );
}

export function addressGroups(rows) {
  const groups = new Map();
  rows.forEach((row, index) => {
    const group = groups.get(row.property_id) || { property: row, indices: [] };
    group.indices.push(index);
    groups.set(row.property_id, group);
  });
  return [...groups.values()];
}

export function thumbnailURL(source) {
  try {
    const url = new URL(source);
    if (
      ["thumb.wikimedia.org", "upload.wikimedia.org"].includes(url.hostname) &&
      url.pathname.includes("/wikipedia/commons/thumb/")
    ) {
      url.pathname = url.pathname.replace(/\/\d+px-([^/]+)$/, "/250px-$1");
      return url.href;
    }
  } catch {
    /* Fixture images can use a same-origin path. */
  }
  return source;
}
