const continentalStates = new Set("AL AZ AR CA CO CT DE DC FL GA ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY".split(" "));
export const imageryService = "https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer";
export const imageryCredit = "https://catalog.data.gov/dataset/national-agriculture-imagery-program-naip-imagery";

export function aerialImageURL({ state, lat, lon }, thumbnail = false) {
  if (!continentalStates.has(state) || !Number.isFinite(lat) || !Number.isFinite(lon)) return null;
  if (lat < 24 || lat > 50 || lon < -125 || lon > -66) return null;
  // Request a 192 by 108 metre crop, centered on the source's recorded point.
  const latitudeRadius = 54 / 111320;
  const longitudeRadius = 96 / (111320 * Math.cos(lat * Math.PI / 180));
  const bbox = [lon - longitudeRadius, lat - latitudeRadius, lon + longitudeRadius, lat + latitudeRadius];
  const query = new URLSearchParams({
    bbox: bbox.map(value => value.toFixed(7)).join(","),
    bboxSR: "4326", imageSR: "3857", size: thumbnail ? "192,108" : "480,270", bandIds: "0,1,2", format: "jpg", f: "image"
  });
  return imageryService + "/exportImage?" + query;
}
