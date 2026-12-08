import Link from "next/link";
import { ArrowRight, Building2, MapPin, Star, Layers3 } from "lucide-react";
import { read } from "@/lib/server";
import { discoverUrl, label, ratingText } from "@/lib/format.mjs";
import { stateName } from "@/lib/states.mjs";
import type { SearchData } from "@/lib/models";
import { SearchBox } from "@/components/SearchBox";
import { Filters } from "@/components/Filters";
import { ServiceState } from "@/components/ServiceState";
export const metadata = { title: "Discover landlords" };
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
  const filters = { q, state, review, lat, lon, radius_km };
  const query = new URLSearchParams();
  for (const [k, v] of Object.entries({
    q,
    state,
    lat,
    lon,
    radius_km,
    cursor,
    limit: "16",
  }))
    if (v) query.set(k, v);
  const { data, status } = await read<SearchData>("/landlords?" + query);
  return (
    <div className="frame contentPage">
      <span className="eyebrow">
        <i className="stroke" />
        Landlord directory
      </span>
      <h1>{review ? "Choose a profile to review" : "Discover landlords"}</h1>
      <p className="lead">
        {review
          ? "Find the landlord or management company responsible during your tenancy."
          : "Find documented landlords, housing authorities and managers by name or rental address."}
      </p>
      <div className="wideSearch">
        <SearchBox initial={q} cursor={cursor} {...filters} />
        <p className="smallNote">
          <Link href={"/properties?" + new URLSearchParams({ q, state })}>
            Search rental property records
          </Link>
        </p>
      </div>
      <div className="resultsGrid">
        <Filters {...filters} />
        <section>
          <div className="listTitle">
            <h2>
              {q
                ? "Results for “" + q + "”"
                : state
                  ? "Profiles in " + stateName(state)
                  : "Landlord profiles"}
            </h2>
            {(q || state || lat) && (
              <Link href={discoverUrl({ review })}>Clear filters</Link>
            )}
          </div>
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
                    <Building2 size={23} />
                  </div>
                  <div className="resultDetails">
                    <small>{label(item.kind)}</small>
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
