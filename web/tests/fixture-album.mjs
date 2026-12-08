export function fixtureAlbum(url, landlord, property) {
  const route = url.pathname.match(
    /^\/api\/landlords\/(7|8|9)\/(photos|mapped-properties)$/,
  );
  if (!route) return null;
  const id = Number(route[1]);
  const photo = {
    ...property.photos[0],
    property_id: 41,
    address: property.address,
    city: property.city,
    state: property.state,
    zip: property.zip,
    role: "manager",
    relationship_status: "historical",
  };
  const seattle = {
    ...photo,
    id: 103,
    property_id: 43,
    address: "43 Rainier Street",
    city: "Seattle",
    state: "WA",
    zip: "98101",
    relationship_status: "current",
    caption: "Test façade photographed at 43 Rainier Street",
    url: "/api/property-photos/43/fixture",
    source_url: "https://example.test/photographs/43",
    address_evidence_url: "https://example.test/address-evidence/43",
  };
  const photos =
    id === 7
      ? [
          photo,
          { ...photo, id: 102, caption: "Courtyard at 12 Test Lane" },
          seattle,
        ]
      : [];
  const mapped =
    id === 9
      ? []
      : [
          {
            id: 42,
            property_id: 42,
            address: "14 Test Lane",
            city: "Test City",
            state: "NY",
            zip: "10001",
            lat: 40.74,
            lon: -73.96,
            role: "manager",
            relationship_status: "current",
          },
        ];
  const scope = url.searchParams.get("scope") || "all";
  const results = (route[2] === "photos" ? photos : mapped).filter(
    (row) => scope === "all" || row.relationship_status === scope,
  );
  // The small pages exercise cursor boundaries in the browser.
  const start = Number(url.searchParams.get("cursor") || 0);
  const limit = Math.min(2, Number(url.searchParams.get("limit") || 12));
  const items = results.slice(start, start + limit);
  return {
    landlord_id: id,
    landlord_name: landlord.name,
    items,
    next_cursor: start + limit < results.length ? String(start + limit) : null,
  };
}
