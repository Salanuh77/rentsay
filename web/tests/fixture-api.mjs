// Process-local fixtures for browser tests. Production builds do not import this file.
import http from "node:http";
import { fixtureAlbum } from "./fixture-album.mjs";
const accounts = new Map([
  [
    "1",
    {
      handle: "fixture_renter",
      email: null,
      email_verified: false,
      verification_required: false,
    },
  ],
  [
    "google",
    {
      handle: "renter_google_fixture",
      google_linked: true,
      email: "google@example.test",
      email_verified: true,
      verification_required: false,
    },
  ],
]);
const tokens = new Map();
function fixtureSession(req) {
  return accounts.get(
    (req.headers.cookie || "").match(/(?:^|;\s*)fixture_auth=([^;]+)/)?.[1],
  );
}
async function bodyJSON(req) {
  let value = "";
  for await (const chunk of req) value += chunk;
  return JSON.parse(value || "{}");
}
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
  photos: [
    {
      id: 101,
      url: "/api/property-photos/41/fixture",
      caption: "Test façade photographed at 12 Test Lane",
      source_url: "https://example.test/photographs/41",
      license_url: "https://creativecommons.org/licenses/by/4.0/",
      license: "CC BY 4.0",
      attribution: "Fixture photographer",
      address_evidence_url: "https://example.test/address-evidence/41",
    },
  ],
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
const seattleProperty = {
  ...property, id:43,address:"43 Rainier Street",city:"Seattle",state:"WA",zip:"98101",withdrawn_at:null,
  album_landlord_id:7,photos:[{...property.photos[0],id:103,url:"/api/property-photos/43/fixture",caption:"Test façade photographed at 43 Rainier Street"}]
};
const bostonRental = {
  id: 61, address: "25 Sample Street", city: "Boston", state: "MA",
  metrolist_opportunities: ["first", "waitlist", "lottery"].map((kind) => ({
    id: kind, kind, url: "https://www.boston.gov/metrolist/" + kind,
    listed_on: "2026-11-01", deadline: kind === "lottery" ? "2099-03-01" : null,
    checked_at: "2026-12-09T01:00:00Z",
    units: kind === "first" ? [{ bedrooms: 0, monthly_usd_cents: 112500, ami_percent: 60 }] : [],
  })),
};
const ruralRental = {
  id: 62, address: "33 Rural Lane", city: "Orange", state: "MA",
  usda_projects: [{
    project_id: "001", project_name: "Sample Grove", total_units: 18, vacant_units: 2,
    report_date: "2026-11-17", unit_mix: [{ bedrooms: 1, units: 12 }, { bedrooms: 2, units: 6 }],
    source_url: "https://www.sc.egov.usda.gov/data/MFH_section_515.html",
  }],
};
const nyRental = {
  id: 63, address: "14 Hudson Way", city: "Albany", state: "NY",
  ny_opportunities: [{
    id: "ny-1", kind: "lottery", source_title: "New York Housing",
    url: "https://example.test/ny/1", listed_on: null, deadline: "2099-01-23",
    checked_at: "2026-12-09", income_restricted: true,
    units: [{bedrooms: 1, monthly_usd_cents: 98700, ami_percent: 55}],
  }],
};
const managerListing = {
  id: 19, address: property.address, url: "https://listing.example.test/unit/14",
  unit_label: "Unit 14", bedrooms: 0, bathrooms: 1, monthly_usd_cents: 120050,
  expires: "2099-01-01", source_title: "Fixture licensed partner",
  source_url: "https://listing.example.test", source_terms_url: "https://listing.example.test/terms",
};
function rentalApplications(params) {
  const landlordLink = [{ id: 61, name: "Sample Homes", role: "manager" }];
  const opportunities = [
    { id: "partner:19", property_id: property.id, address: property.address, city: property.city,
      state: property.state, landlords: [], kind: "advertised", source_title: managerListing.source_title,
      source_terms_url: managerListing.source_terms_url, url: managerListing.url,
      expires: managerListing.expires, listed_on: null, deadline: null, checked_at: "2026-12-09",
      income_restricted: null, units: [{ unit_label: managerListing.unit_label, bedrooms: managerListing.bedrooms,
        bathrooms: managerListing.bathrooms, monthly_usd_cents: managerListing.monthly_usd_cents, ami_percent: null }] },
    ...bostonRental.metrolist_opportunities.map(application => ({
      address: bostonRental.address, city: "Boston", state: "MA", property_id: 61,
      landlords: landlordLink, ...application, source_title: "Boston Metrolist",
    })),
    { address: nyRental.address, city: "Albany", state: "NY", property_id: 63,
      landlords: landlordLink, ...nyRental.ny_opportunities[0] },
    { id: "ma-4", address: "52 Valley Road", city: "Greenfield", state: "MA",
      property_id: null, landlords: [], kind: "first", source_title: "Boston Metrolist",
      url: "https://example.test/ma/4", deadline: null, checked_at: "2026-12-09",
      income_restricted: false, units: [{ bedrooms: 2, monthly_usd_cents: 147500, ami_percent: null }] },
    ...Array.from({length: 25}, (_, i) => ({
      id: "ny-wait-" + i, address: (i + 1) + " Canal Street", city: "Buffalo", state: "NY",
      property_id: null, landlords: [], kind: "waitlist", source_title: "New York Housing",
      url: "https://example.test/wait/" + i, deadline: null, checked_at: "2026-12-09", units: [],
    })),
  ];
  const matches = opportunities.filter(item =>
    (!params.get("state") || item.state === params.get("state")) &&
    (!params.get("kind") || item.kind === params.get("kind")) &&
    item.city.toLowerCase().includes((params.get("city") || "").toLowerCase()));
  const offset = Number(params.get("offset") || 0);
  const end = offset + Number(params.get("limit") || 24);
  return { items: matches.slice(offset, end), total: matches.length, next_offset: end < matches.length ? end : null };
}
const groups = {
  people: [{ ...landlord, id: 17, name: "Zoe Fixture", kind: "individual" }],
  companies: [landlord],
  authorities: [
    {
      ...landlord,
      id: 18,
      name: "Area Fixture Housing Authority",
      kind: "housing authority",
    },
  ],
};
function thumbnailLandlords() {
  const properties = [
    [41, "12 Test Lane", 40.7501, -73.9911],
    [44, "44 Harbor Avenue", null, null],
    [45, "45 Birch Road", 40.7315, -73.9975],
    [46, "46 Valley Street", null, null],
  ];
  return properties.map(([id, address, lat, lon], index) => {
    const rental = {
      id, address, city: "Test City", state: "NY", zip: "10001", lat, lon,
      role: "manager", verification: "documented", relationship_status: "current",
    };
    return {
      ...landlord, id: 501 + index, name: "Thumbnail fixtures " + (index + 1),
      location_status: "current", representative_property: rental,
      photo_property: index === 0 ? {...rental, photos: property.photos} : null,
      album_url: index === 0 ? "/landlords/501/photos" : null,
    };
  });
}
const review = {
  id: 10,
  handle: "tenant_fixture",
  property_id: 41,
  property: {id:41,address:"12 Test Lane",city:"Test City",state:"NY",zip:"12345"},
  property_scores: {laundry:3,internet:4},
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
    if (["/api/property-photos/41/fixture","/api/property-photos/43/fixture"].includes(u.pathname)) {
      res.writeHead(200, { "content-type": "image/png" });
      res.end(
        Buffer.from(
          "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aE14AAAAASUVORK5CYII=",
          "base64",
        ),
      );
      return;
    }
    if (u.pathname === "/api/sponsorships/23/visit") {
      res.writeHead(302, {
        location: "https://fixture-business.example/services",
      });
      res.end();
      return;
    }
    let status = 200,
      payload = {};
    const write = (s, data) => {
      status = s;
      payload = data;
    };
    const album = fixtureAlbum(u, landlord, property);
    if (album) payload=album;
    else if (req.method === "GET" && u.pathname === "/api/health")
      payload = { ok: true };
    else if (
      u.pathname === "/api/sponsorship-inquiries" &&
      req.method === "POST"
    )
      write(201, { status: "received" });
    else if (u.pathname === "/api/sponsorships")
      payload = {
        items:
          u.searchParams.get("state") === "NY" &&
          u.searchParams.get("city") === "Test City"
            ? [
                {
                  id: 23,
                  business_name: "Fixture Plumbing",
                  city: "Test City",
                  state: "NY",
                  website: "https://fixture-business.example/services",
                  click_url: "/api/sponsorships/23/visit",
                },
              ]
            : [],
      };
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
          "laundry","parking","elevators","internet",
          "condition",
        ],
      };
    else if (/^\/api\/properties\/\d+\/tenant-photos$/.test(u.pathname))
      payload = { items: [] };
    else if (u.pathname === "/api/properties" && u.searchParams.get("q") === "12 Arbor") {
      const prefix = u.searchParams.get("match") === "street";
      const first = {...property,id:801,address:"12 Arbor Street",city:"Bangor",state:"ME",photos:[]};
      const second = {...first,id:802,address:"112 Arbor Street"};
      payload = {items:prefix ? [first] : [first,second],next_cursor:null,...(prefix ? {match:"street"}:{})};
    } else if (u.pathname === "/api/properties")
      payload = {
        items: u.searchParams.get("state") === "WA" ? [seattleProperty] : u.searchParams.get("lat") ? [{...property, distance_km:1.2}] : u.searchParams.get("q")?.includes("Missing")
          ? []
          : u.searchParams.get("has_photo") === "1" &&
              u.searchParams.get("state") &&
              u.searchParams.get("state") !== "NY"
            ? []
            : [property],
        next_cursor: null,
      };
    else if (u.pathname === "/api/rentals")
      payload = rentalApplications(u.searchParams);
    else if (u.pathname === "/api/metrolist")
      payload = { items: [bostonRental] };
    else if (u.pathname === "/api/usda-projects")
      payload = { items: u.searchParams.get("state") === "AK" ? [] : [ruralRental], next_cursor: null };
    else if (u.pathname === "/api/properties/63")
      payload = { ...nyRental, photos: [], relationships: [], scores: [] };
    else if (u.pathname === "/api/properties/61" || u.pathname === "/api/properties/62")
      payload = { ...(u.pathname.endsWith("61") ? bostonRental : ruralRental), photos: [], relationships: [], scores: [] };
    else if (u.pathname === "/api/properties/43")
      payload = {...seattleProperty, relationships:[{landlord_id:7,name:landlord.name,role:"manager",verification:"documented",source_url:"https://example.test/register",source_title:"Fixture rental register"}],scores:[]};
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
        listings: [managerListing],
        amenity_facts: [
          {category:"elevators",detail:"The city classifies this building as an elevator apartment building.",source_title:"Fixture building register",source_url:"https://example.test/building/41",observed_at:"2026-01-01",date_kind:"publisher_updated"},
          {category:"parking",detail:"Limited on-site parking",source_title:"Fixture housing authority",source_url:"https://example.test/authority/41",observed_at:"2026-01-02",date_kind:"checked"}
        ],
        scores: [{ category: "noise", average: 4.5, count: 2 },{ category:"laundry",average:3,count:1 }],
      };
    else if (u.pathname === "/api/properties/42")
      payload = {
        ...property,
        id: 42,
        photos: [],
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
    else if (u.pathname === "/api/submissions" && req.method === "POST") {
      const account = fixtureSession(req);
      if (!account) write(401, { error: "Sign in." });
      else if (account.verification_required)
        write(403, { error: "Verify your email address." });
      else write(201, { id: 73, status: "pending" });
    } else if (u.pathname === "/api/stats")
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
        items:
            u.searchParams.get("q") === "Thumbnail fixtures" ? thumbnailLandlords() :
            u.searchParams.get("has_photo") === "1" ? [{...landlord,photo_property:{...seattleProperty,role:"manager",relationship_status:"current"},album_url:"/landlords/7/photos"}] : u.searchParams.get("q") === "no-match"
            ? []
            : groups[u.searchParams.get("group")] ||
              (u.searchParams.get("q") || u.searchParams.get("state")
                ? [landlord]
                : Object.values(groups).flat()),
        next_cursor: u.searchParams.has("cursor") ? null : "fixture_page_two",
      };
    else if (u.pathname === "/api/landlords/61")
      payload = {
        ...landlord, id: 61, name: "Sample Homes", properties: [], reviews: [],
        listings: [], violations: [], rental_reports: [bostonRental, ruralRental, nyRental],
      };
    else if (u.pathname === "/api/landlords/7")
      payload = {
        ...landlord,
        properties: [
          u.searchParams.has("property_cursor")
            ? {
                ...property,
                id: 42,
                photos: [],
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
    else if (u.pathname === "/api/auth/options")
      payload = { google: true, email_verification: true };
    else if (u.pathname === "/api/auth/google/start") {
      const current = (req.headers.cookie || "").match(
        /(?:^|;\s*)fixture_auth=([^;]+)/,
      )?.[1];
      if (
        u.searchParams.get("link") === "1" &&
        req.headers.cookie?.includes("fixture_old_session=1")
      ) {
        res.writeHead(303, { location: "/account?auth_error=reauth" });
        res.end();
        return;
      }
      const state =
        u.searchParams.get("link") === "1" && accounts.has(current)
          ? "link_" + current
          : "fixture";
      res.writeHead(303, {
        location: "https://accounts.google.com/o/oauth2/v2/auth?state=fixture",
        "set-cookie":
          "fixture_google_state=" + state + "; Path=/; HttpOnly; SameSite=Lax",
      });
      res.end();
      return;
    } else if (u.pathname === "/api/auth/google/callback") {
      const state = (req.headers.cookie || "").match(
        /(?:^|;\s*)fixture_google_state=([^;]+)/,
      )?.[1];
      const current = (req.headers.cookie || "").match(
        /(?:^|;\s*)fixture_auth=([^;]+)/,
      )?.[1];
      const linking = state === "link_" + current && accounts.has(current);
      const ok =
        (state === "fixture" || linking) &&
        u.searchParams.get("code") === "accepted";
      if (ok && linking) {
        const a = accounts.get(current);
        a.google_linked = true;
        a.email_verified = true;
        a.verification_required = false;
      }
      res.writeHead(303, {
        location: ok ? "/account" : "/account?auth_error=google",
        "set-cookie": ok
          ? [
              "fixture_google_state=; Max-Age=0; Path=/",
              "fixture_auth=" +
                (linking ? current : "google") +
                "; Path=/; HttpOnly; SameSite=Lax",
            ]
          : ["fixture_google_state=; Max-Age=0; Path=/"],
      });
      res.end();
      return;
    } else if (
      u.pathname === "/api/auth/me" ||
      u.pathname === "/api/auth/email/request" ||
      u.pathname === "/api/auth/email/verify"
    ) {
      const account = fixtureSession(req);
      if (!account) write(401, { error: "Sign in." });
      else if (u.pathname === "/api/auth/me") payload = account;
      else if (u.pathname === "/api/auth/email/request") {
        const { email } = await bodyJSON(req);
        account.email = email;
        tokens.set(account.handle, "resent-" + account.handle);
        write(202, { status: "queued" });
      } else {
        const { token } = await bodyJSON(req);
        if (!token || token !== tokens.get(account.handle))
          write(400, { error: "This link is invalid or expired." });
        else {
          account.email_verified = true;
          account.verification_required = false;
          tokens.delete(account.handle);
          payload = { status: "verified" };
        }
      }
    } else if (u.pathname === "/api/auth/logout") {
      res.setHeader("Set-Cookie", "fixture_auth=; Max-Age=0; Path=/");
      payload = {};
    } else if (
      u.pathname === "/api/auth/login" ||
      u.pathname === "/api/auth/register"
    ) {
      const { handle, email } = await bodyJSON(req);
      if (u.pathname.endsWith("/register")) {
        accounts.set(handle, {
          handle,
          email,
          email_verified: false,
          verification_required: true,
        });
        tokens.set(handle, "initial-" + handle);
      }
      const id = accounts.has(handle) ? handle : "1";
      res.setHeader(
        "Set-Cookie",
        "fixture_auth=" + id + "; Path=/; HttpOnly; SameSite=Lax",
      );
      payload = accounts.get(id);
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
