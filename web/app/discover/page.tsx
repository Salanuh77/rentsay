import Link from "next/link";
import { Suspense } from "react";
import {
  ArrowRight,
  Building2,
  MapPin,
  Star,
  Layers3,
  Camera,
  UserRound,
  Landmark,
} from "lucide-react";
import { read } from "@/lib/server";
import { discoverUrl, label, landlordKind, ratingText } from "@/lib/format.mjs";
import { stateName } from "@/lib/states.mjs";
import type { PropertyAddress, SearchData } from "@/lib/models";
import { PropertyPhoto } from "@/components/PropertyPhoto";
import { creditedPhotos } from "@/lib/photos.mjs";
import { SearchBox } from "@/components/SearchBox";
import { Filters } from "@/components/Filters";
import { ServiceState } from "@/components/ServiceState";
import { SponsoredPlacement } from "@/components/SponsoredPlacement";
export const metadata = { title: "Discover landlords" };
const groups = [
  ["", "All"],
  ["people", "Individual landlords"],
  ["companies", "Companies"],
  ["authorities", "Housing authorities"],
];
export default async function Discover({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;
  const get = (k: string) =>
    typeof params[k] === "string" ? (params[k] as string) : "";
  const q = get("q"),
    state = get("state"),
    review = get("review") === "1",
    lat = get("lat"),
    lon = get("lon"),
    radius_km = get("radius_km"),
    cursor = get("cursor");
  const group = groups.some(([key]) => key === get("group"))
    ? get("group")
    : "";
  const filters = { q, state, group, review, lat, lon, radius_km };
  const query = new URLSearchParams();
  for (const [k, v] of Object.entries({
    q,
    state,
    group,
    lat,
    lon,
    radius_km,
    cursor,
    limit: "16",
  }))
    if (v) query.set(k, v);
  const showFeature = !q && !lat && !review && !cursor;
  const [{ data, status }, photoResults] = await Promise.all([
    read<SearchData>("/landlords?" + query),
    showFeature
      ? read<{ items: PropertyAddress[] }>(
          "/properties?" +
            new URLSearchParams({
              has_photo: "1",
              limit: "1",
              ...(state ? { state } : {}),
            }),
        )
      : null,
  ]);
  const feature = photoResults?.data?.items[0];
  const photo = creditedPhotos(feature?.photos)[0];
  const sponsorCity =
    data?.items.find(
      (item) =>
        item.state === state &&
        item.city?.toLowerCase() === q.trim().toLowerCase(),
    )?.city || "";
  return (
    <div className="frame contentPage">
      <div
        className={"discoverHeader" + (feature && photo ? " withPhoto" : "")}
      >
        <div className="discoverIntro">
          <span className="eyebrow">
            <i className="stroke" />
            Landlord directory
          </span>
          <h1>
            {review ? "Choose a profile to review" : "Discover landlords"}
          </h1>
          <p className="lead">
            {review
              ? "Find the landlord or management company responsible during your tenancy."
              : "Search by landlord name, rental address, city or ZIP code."}
          </p>
          <div className="wideSearch">
            <SearchBox initial={q} cursor={cursor} {...filters} />
            <p className="smallNote">
              <Link href={"/properties?" + new URLSearchParams({ q, state })}>
                Search rental property records
              </Link>
              {" · "}
              <Link
                href={
                  "/properties?" +
                  new URLSearchParams({
                    ...(q ? { q } : {}),
                    ...(state ? { state } : {}),
                    has_photo: "1",
                  })
                }
              >
                Browse properties with photos
              </Link>
            </p>
          </div>
        </div>
        {feature && photo && (
          <aside className="discoveryPhoto" aria-label="Photographed property">
            <span className="eyebrow">
              <Camera size={14} /> Property photograph
            </span>
            <PropertyPhoto photo={photo} property={feature} linked priority />
          </aside>
        )}
      </div>
      <div className="resultsGrid">
        <div className="discoverySide">
          <Filters {...filters} />
          {!review && /^[A-Z]{2}$/.test(state) && (
            <Suspense fallback={null}>
              <SponsoredPlacement state={state} city={sponsorCity} />
            </Suspense>
          )}
        </div>
        <section>
          <div className="listTitle">
            <h2>
              {q
                ? "Results for “" + q + "”"
                : state
                  ? "Profiles in " + stateName(state)
                  : "Landlord profiles"}
            </h2>
            {(q || state || lat || group) && (
              <Link href={discoverUrl({ review })}>Clear filters</Link>
            )}
          </div>
          <nav className="landlordGroups" aria-label="Landlord type">
            {groups.map(([key, name]) => (
              <Link
                key={key}
                href={discoverUrl({ ...filters, group: key })}
                aria-current={key === group ? "page" : undefined}
              >
                {name}
              </Link>
            ))}
          </nav>
          {!data ? (
            <ServiceState
              title={status === 400 ? "Check your search filters" : undefined}
              message={
                status === 400
                  ? "Try another search term or remove your location filters."
                  : undefined
              }
            />
          ) : !data.items?.length ? (
            <ServiceState
              title="No matching profiles"
              message="Coverage varies by area and source. Try another address or city, or request a profile."
              href="/requests?kind=profile"
              label="Request a profile"
            />
          ) : (
            <div className="resultList">
              {data.items.map((item) => (
                <Link
                  href={
                    "/landlords/" +
                    item.id +
                    (review
                      ? "/review"
                      : "?back=" +
                        encodeURIComponent(discoverUrl({ ...filters, cursor })))
                  }
                  className="resultCard"
                  key={item.id}
                >
                  <div className="entityIcon">
                    {item.kind === "individual" ? (
                      <UserRound size={23} />
                    ) : item.kind === "housing authority" ? (
                      <Landmark size={23} />
                    ) : (
                      <Building2 size={23} />
                    )}
                  </div>
                  <div className="resultDetails">
                    <small>{landlordKind(item.kind)}</small>
                    <h3>{item.name}</h3>
                    <p>
                      <span>
                        <MapPin size={14} />
                        {[item.city, item.state].filter(Boolean).join(", ") ||
                          "Location unavailable"}
                        {item.location_status &&
                          item.location_status !== "current" &&
                          " · " + label(item.location_status) + " relationship"}
                      </span>
                      <span>
                        <Layers3 size={14} />
                        {item.property_count}{" "}
                        {item.property_count === 1 ? "property" : "properties"}
                      </span>
                    </p>
                    <span className="ratingLine">
                      <Star size={14} />
                      {ratingText(item.rating, item.review_count)}
                    </span>
                  </div>
                  <ArrowRight size={19} />
                </Link>
              ))}
            </div>
          )}
          {data?.next_cursor && (
            <Link
              className="button light next"
              href={discoverUrl({
                ...filters,
                cursor: String(data.next_cursor),
              })}
            >
              Next profiles <ArrowRight size={16} />
            </Link>
          )}
          <p className="smallNote">
            Missing a landlord?{" "}
            <Link href="/requests?kind=profile">Request a profile</Link>
            {" · "}
            <Link href="/contribute">Add a landlord or property</Link>
          </p>
        </section>
      </div>
    </div>
  );
}
