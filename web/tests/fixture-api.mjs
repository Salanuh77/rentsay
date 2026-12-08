// Process-local fixtures for browser tests. Production builds do not import this file.
import http from "node:http";
const landlord = {
  id: 7,
  name: "Fixture Housing Cooperative",
  kind: "corporation",
  rating: 4,
  review_count: 1,
  property_count: 1,
  location_status: "historical",
  city: "Test City",
  state: "NY",
};
const property = {
  id: 41,
  address: "12 Test Lane",
  city: "Test City",
  state: "NY",
  zip: "00000",
  lat: null,
  lon: null,
  role: "manager",
  verification: "documented",
  confidence: 0.85,
  source_url: "https://example.test/source",
  source_title: "Test rental register",
  observed_at: "2024-01-01",
  withdrawn_at: "2025-01-01",
  effective_from: null,
  effective_to: null,
};
const review = {
  id: 10,
  handle: "tenant_fixture",
  rating: 4,
  body: "A clear lease and consistent communication.",
  scores: { communication: 4 },
  would_rent_again: true,
  verified: false,
  response: "Thank you for sharing.",
  created_at: "2025-01-01",
};
http
  .createServer(async (req, res) => {
    const u = new URL(req.url, "http://localhost");
    let status = 200,
      payload = {};
    const write = (s, data) => {
      status = s;
      payload = data;
    };
    if (req.method === "GET" && u.pathname === "/api/health")
      payload = { ok: true };
    else if (u.pathname === "/api/property-categories")
      payload = {
        items: [
          "noise",
          "pests",
          "heating_cooling",
          "plumbing",
          "safety",
          "common_areas",
          "accessibility",
          "condition",
        ],
      };
    else if (u.pathname === "/api/properties")
      payload = { items: [property], next_cursor: null };
    else if (u.pathname === "/api/properties/41")
      payload = {
        ...property,
        relationships: [
          {
            landlord_id: 7,
            name: landlord.name,
            role: property.role,
            verification: property.verification,
            source_title: property.source_title,
            source_url: property.source_url,
            withdrawn_at: property.withdrawn_at,
          },
        ],
        scores: [{ category: "noise", average: 4.5, count: 2 }],
      };
    else if (u.pathname === "/api/properties/42")
      payload = {
        ...property,
        id: 42,
        address: "14 Test Lane",
        community_submitted: true,
        relationships: [
          {
            landlord_id: 7,
            name: landlord.name,
            role: "manager",
            verification: "submitted",
            reviewable: true,
            source_title: "Community submission",
            source_url: "/api/submissions/73",
          },
        ],
        scores: [],
      };
    else if (u.pathname === "/api/submissions/73")
      payload = {
        id: 73,
        landlord_id: 7,
        property_id: 42,
        role: "manager",
        approved_at: "2026-01-01T00:00:00Z",
      };
    else if (u.pathname === "/api/submissions" && req.method === "POST")
      write(req.headers.cookie?.includes("fixture_auth=1") ? 201 : 401, {
        id: 73,
        status: "pending",
      });
    else if (u.pathname === "/api/stats")
      payload = { landlords: 10, properties: 55, states: 50, reviews: 1 };
    else if (u.pathname === "/api/coverage/NY")
      payload = {
        state: "NY",
        directory_sources: [
          {
            title: "Fixture rental register",
            upstream_rows: 21,
            indexed_rows: 18,
            last_import: "2024-01-01",
            publisher_url: "https://example.test/register",
          },
        ],
        research_sources: [
          {
            locality: "Test County",
            title: "Parcel boundaries",
            purpose: "parcel matching",
            clearance: "pending publisher terms review",
            publisher_url: "https://example.test/parcels",
            terms_url: "https://example.test/terms",
            checked: "2025-05-01",
          },
        ],
      };
    else if (u.pathname === "/api/coverage")
      payload = {
        items: [
          {
            state: "NY",
            datasets: 5,
            upstream_records: 21,
            indexed_records: 18,
            refreshed: "2024-01-01",
          },
        ],
      };
    else if (
      u.pathname === "/api/landlords" &&
      u.searchParams.get("q") === "source-offline"
    )
      write(503, { error: "Search temporarily unavailable." });
    else if (u.pathname === "/api/landlords")
      payload = {
        items: u.searchParams.get("q") === "no-match" ? [] : [landlord],
        next_cursor: u.searchParams.has("cursor") ? null : "fixture_page_two",
      };
    else if (u.pathname === "/api/landlords/7")
      payload = {
        ...landlord,
        properties: [
          u.searchParams.has("property_cursor")
            ? {
                ...property,
                id: 42,
                address: "14 Test Lane",
                lat: 40.74,
                lon: -73.96,
              }
            : property,
        ],
        next_property_cursor: u.searchParams.has("property_cursor")
          ? null
          : "41",
        reviews: [review],
        listings: [],
        violations: [],
      };
    else if (u.pathname === "/api/landlords/7/linked") payload = { items: [] };
    else if (
      u.pathname === "/api/landlords/8" ||
      u.pathname === "/api/landlords/9"
    ) {
      const reviewable = u.pathname.endsWith("/9");
      payload = {
        ...landlord,
        id: reviewable ? 9 : 8,
        reviewable,
        kind: reviewable ? "recorded owner" : "corporation",
        properties: [property],
        reviews: [],
        listings: [],
        violations: [],
      };
    } else if (u.pathname === "/api/categories")
      payload = { items: ["communication", "maintenance"] };
    else if (u.pathname === "/api/auth/me")
      req.headers.cookie?.includes("fixture_auth=1")
        ? write(200, { handle: "fixture_renter" })
        : write(401, { error: "Sign in." });
    else if (
      u.pathname === "/api/auth/login" ||
      u.pathname === "/api/auth/register"
    ) {
      res.setHeader(
        "Set-Cookie",
        "fixture_auth=1; Path=/; HttpOnly; SameSite=Lax",
      );
      payload = { handle: "fixture_renter" };
    } else if (u.pathname === "/api/landlords/7/reviews") {
      let body = "";
      for await (const chunk of req) body += chunk;
      const d = JSON.parse(body);
      if (
        req.headers.origin !== "http://127.0.0.1:4311" ||
        !req.headers.cookie?.includes("fixture_auth=1") ||
        d.rating !== 4 ||
        d.scores.communication !== 5 ||
        d.would_rent_again !== true ||
        d.property_id !== 41
      )
        write(422, { error: "Invalid review fields or session" });
      else write(201, { id: 99, status: "pending" });
    } else if (u.pathname === "/api/requests")
      write(201, { id: 9, status: "open" });
    else write(404, { error: "Profile not found." });
    res.writeHead(status, { "content-type": "application/json" });
    res.end(JSON.stringify(payload));
  })
  .listen(4312, "127.0.0.1");
