import Link from "next/link";
import { Suspense } from "react";
import {
  ArrowRight,
  Building2,
  MapPin,
  Star,
  Layers3,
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
import styles from "./discovery.module.css";
export const metadata = { title: "Buildings and landlord reviews" };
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
  const search = get("search");
  const area = lat && lon ? get("area").slice(0, 120) : "";
  const filters = {
    q,
    state,
    group,
    review,
    lat,
    lon,
    radius_km,
    search,
    area,
  };
  const addressMode =
    !review &&
    (search === "address" ||
      (search !== "landlord" && !q && !group && !lat && !cursor));
  function modeHref(mode: string) {
    return discoverUrl({ ...filters, cursor, search: mode });
  }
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
    <div className={"frame contentPage " + styles.page}>
      <div
        className={
          styles.hero + (feature && photo ? " " + styles.withPhoto : "")
        }
      >
        <div className={styles.heroCopy}>
          <span className={styles.kicker}>
            <span aria-hidden="true" />{" "}
            {review ? "Tenant reviews" : "Rental research"}
          </span>
          <h1>
            {review ? (
              "Choose a profile to review"
            ) : (
              <>
                Know who you’re <em>renting from.</em>
              </>
            )}
          </h1>
          <p className={styles.intro}>
            {review
              ? "Find the landlord or management company responsible during your tenancy."
              : "Look up a building, see who’s behind it and read what fellow renters experienced."}
          </p>
          <div className={styles.searchArea}>
            {!review && (
              <nav aria-label="Search type" className={styles.modes}>
                <Link
                  href={modeHref("address")}
                  aria-current={addressMode ? "page" : undefined}
                  scroll={false}
                >
                  <MapPin size={15} />
                  Building address
                </Link>
                <Link
                  href={modeHref("landlord")}
                  aria-current={!addressMode ? "page" : undefined}
                  scroll={false}
                >
                  <UserRound size={15} />
                  Landlord name
                </Link>
              </nav>
            )}
            <SearchBox
              key={String(addressMode)}
              initial={q}
              cursor={cursor}
              {...filters}
              property={addressMode}
              placeholder={
                addressMode
                  ? "Street address, city or ZIP code"
                  : "Landlord or management company"
              }
            />
            <div className={styles.quickLinks}>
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
              <Link href="/coverage#state-openings">
                Rental openings and waitlists
              </Link>
            </div>
          </div>
        </div>
        {feature && photo && (
          <aside
            className={"discoveryPhoto " + styles.feature}
            aria-label="Photographed property"
          >
            <PropertyPhoto photo={photo} property={feature} linked priority />
          </aside>
        )}
      </div>
      <div className={styles.sectionHeading}>
        <h2>Explore landlords</h2>
        <Link className="arrowLink" href="/atlas">
          View the atlas <ArrowRight size={15} />
        </Link>
      </div>
      <div className={"resultsGrid " + styles.results}>
        <div className="discoverySide">
          <Filters {...filters} />
          {!review && /^[A-Z]{2}$/.test(state) && (
            <Suspense fallback={null}>
              <SponsoredPlacement state={state} city={sponsorCity} />
            </Suspense>
          )}
        </div>
        <section>
          {(q || state || lat || group) && (
            <div className="listTitle">
              <h3>
                {q
                  ? "Results for “" + q + "”"
                  : state
                    ? "Profiles in " + stateName(state)
                    : "Landlord profiles"}
              </h3>
              <Link href={discoverUrl({ review, search })}>Clear filters</Link>
            </div>
          )}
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
