import Link from "next/link";
import { Suspense } from "react";
import { read } from "@/lib/server";
import {
  discoverUrl,
  displayLandlordName,
  label,
  landlordKind,
  ratingText,
} from "@/lib/format.mjs";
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
type Building = PropertyAddress & {
  album_landlord_id?: number | null;
  distance_km?: number | null;
};
type Buildings = { items: Building[]; next_cursor?: string };
type Params = Record<string, string | string[] | undefined>;

export default async function Discover({
  searchParams,
}: {
  searchParams: Promise<Params>;
}) {
  const params = await searchParams;
  const get = (key: string) =>
    typeof params[key] === "string" ? (params[key] as string) : "";
  const q = get("q"),
    state = get("state"),
    review = get("review") === "1",
    lat = get("lat"),
    lon = get("lon"),
    radius_km = get("radius_km"),
    cursor = get("cursor"),
    search = get("search");
  const group = groups.some(([key]) => key === get("group"))
    ? get("group")
    : "";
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
    has_photo: get("has_photo") === "1" ? "1" : "",
  };
  const buildings = !review && !group && search === "address";
  const query = new URLSearchParams({ limit: buildings ? "12" : "16" });
  for (const [key, value] of Object.entries({
    q,
    state,
    lat,
    lon,
    radius_km,
    cursor,
    group,
  }))
    if (value) query.set(key, value);
  const pictured = buildings && !q && !lat && get("all") !== "1";
  if (pictured || (!buildings && filters.has_photo))
    query.set("has_photo", "1");
  const [buildingResponse, landlordResponse, featuredBuildings] =
    await Promise.all([
      buildings ? read<Buildings>("/properties?" + query) : null,
      buildings ? null : read<SearchData>("/landlords?" + query),
      !buildings &&
      !q &&
      !lat &&
      !cursor &&
      !review &&
      !group &&
      !filters.has_photo
        ? read<Buildings>(
            "/properties?" +
              new URLSearchParams({
                has_photo: "1",
                limit: "1",
                ...(state ? { state } : {}),
              }),
          )
        : null,
    ]);
  const featured = featuredBuildings?.data?.items[0];
  const featuredPhoto = creditedPhotos(featured?.photos)[0];
  const sponsorCity =
    landlordResponse?.data?.items.find(
      (item) =>
        item.state === state &&
        item.city?.toLowerCase() === q.trim().toLowerCase(),
    )?.city || "";
  const location = state ? stateName(state) : "";
  const title = buildings
    ? lat
      ? area
        ? "Buildings near " + area
        : "Buildings near you"
      : q
        ? "Buildings matching “" + q + "”"
        : (pictured ? "Buildings with photos" : "Rental buildings") +
          (location ? " in " + location : "")
    : q
      ? "Results for “" + q + "”"
      : filters.has_photo
        ? "Landlords with photo albums"
        : location
          ? "Landlords with rentals in " + location
          : "Meet the landlords";
  const modeHref = (mode: string) =>
    discoverUrl({
      ...filters,
      group: mode === "address" ? "" : group,
      search: mode,
      has_photo: "",
    });
  const seeAll =
    discoverUrl({ ...filters, cursor: "", search: "address" }) + "&all=1";
  const next =
    buildingResponse?.data?.next_cursor || landlordResponse?.data?.next_cursor;
  const nextHref =
    next &&
    discoverUrl({ ...filters, cursor: next }) +
      (buildings && !pictured && !q && !lat ? "&all=1" : "");
  const photosHref =
    "/properties?" +
    new URLSearchParams({
      ...(q ? { q } : {}),
      ...(state ? { state } : {}),
      has_photo: "1",
    });
  const groupLinks = (
    <nav aria-label="Landlord type" className="landlordGroups">
      {groups.map(([key, name]) => (
        <Link
          key={key}
          href={discoverUrl({ ...filters, search: "landlord", group: key })}
          aria-current={!buildings && group === key ? "page" : undefined}
        >
          {name}
        </Link>
      ))}
    </nav>
  );
  return (
    <div className={"frame contentPage " + styles.page}>
      <header
        className={
          styles.lookup +
          (featured && featuredPhoto ? " " + styles.withAlbum : "")
        }
      >
        <div>
          <h1>
            {review
              ? "Choose a profile to review"
              : "Find a landlord or building"}
          </h1>
          {review && (
            <p className={styles.reviewNote}>
              Find the landlord or management company responsible during your
              tenancy.
            </p>
          )}
          {!review && (
            <nav aria-label="Search type" className={styles.modes}>
              <Link
                href={modeHref("landlord")}
                aria-current={!buildings ? "page" : undefined}
                scroll={false}
              >
                Landlord name
              </Link>
              <Link
                href={modeHref("address")}
                aria-current={buildings ? "page" : undefined}
                scroll={false}
              >
                Building address
              </Link>
            </nav>
          )}
          <div className={styles.searchArea}>
            <SearchBox
              key={String(buildings)}
              initial={q}
              cursor={cursor}
              {...filters}
              property={buildings}
              placeholder={
                buildings
                  ? "Street address, city or ZIP code"
                  : "Landlord or management company"
              }
            />
          </div>
          <div className={styles.quickLinks}>
            {!review && (
              <Link
                href={discoverUrl({
                  ...filters,
                  group: "",
                  search: "landlord",
                  has_photo: filters.has_photo ? "" : "1",
                })}
              >
                {filters.has_photo
                  ? "Show all landlords"
                  : "Landlords with photo albums"}
              </Link>
            )}
            <Link href={photosHref}>Browse properties with photos</Link>
            <Link href="/coverage#state-openings">
              Rental openings and waitlists
            </Link>
          </div>
        </div>
        {featured && featuredPhoto && (
          <aside
            className={styles.featured}
            aria-label="Photographed rental property"
          >
            <PropertyPhoto
              photo={featuredPhoto}
              property={featured}
              linked
              showAlbum
              priority
            />
          </aside>
        )}
      </header>
      <div className={"resultsGrid " + styles.results}>
        <section
          id="directory-results"
          className={styles.directory}
          aria-labelledby="results-title"
        >
          <div className={styles.sectionHeading}>
            <h2 id="results-title">{title}</h2>
            <div className={styles.tools}>
              <a className={styles.mobileFilters} href="#search-area">
                Location filters
              </a>
              {q || state || lat || group ? (
                <Link href={discoverUrl({ review, search })}>
                  Clear filters
                </Link>
              ) : (
                <Link href="/atlas">View the atlas</Link>
              )}
            </div>
          </div>
          {!buildings && groupLinks}
          {buildings ? (
            !buildingResponse?.data ? (
              <ServiceState
                title={
                  buildingResponse?.status === 400
                    ? "Check your search area"
                    : undefined
                }
              />
            ) : !buildingResponse.data.items.length ? (
              <ServiceState
                title={
                  pictured
                    ? "No photographed buildings here yet"
                    : "No matching buildings"
                }
                message={
                  pictured
                    ? "Some rental addresses have no published photograph."
                    : "Try a different address or expand the search area."
                }
                href={
                  pictured && state
                    ? seeAll
                    : "/properties" +
                      (state ? "?state=" + encodeURIComponent(state) : "")
                }
                label="Search all property records"
              />
            ) : (
              <div className={styles.buildings}>
                {buildingResponse.data.items.map((property, index) => {
                  const photo = creditedPhotos(property.photos)[0];
                  return (
                    <article
                      key={property.id}
                      className={photo ? styles.building : styles.address}
                    >
                      {photo ? (
                        <PropertyPhoto
                          photo={photo}
                          property={property}
                          linked
                          showAlbum
                          priority={index === 0}
                        />
                      ) : (
                        <div>
                          <h3>
                            <Link href={"/properties/" + property.id}>
                              {property.address}
                            </Link>
                          </h3>
                          <p>
                            {[property.city, property.state, property.zip]
                              .filter(Boolean)
                              .join(", ")}
                          </p>
                        </div>
                      )}
                      {typeof property.distance_km === "number" && (
                        <small>
                          {new Intl.NumberFormat("en-US", {
                            maximumFractionDigits: 1,
                          }).format(property.distance_km)}{" "}
                          km from search center
                        </small>
                      )}
                    </article>
                  );
                })}
              </div>
            )
          ) : !landlordResponse?.data ? (
            <ServiceState
              title={
                landlordResponse?.status === 400
                  ? "Check your search filters"
                  : undefined
              }
            />
          ) : !landlordResponse.data.items.length ? (
            <ServiceState
              title="No matching profiles"
              message="Try another address or city, or request a profile for a missing landlord."
              href="/requests?kind=profile"
              label="Request a profile"
            />
          ) : (
            <div className="resultList">
              {landlordResponse.data.items.map((item) => {
                const photoProperty = item.photo_property;
                const photo = creditedPhotos(photoProperty?.photos)[0];
                const album =
                  item.album_url === "/landlords/" + item.id + "/photos"
                    ? item.album_url
                    : null;
                return (
                  <article key={item.id} className={styles.profileRow}>
                    <Link
                      className="resultCard"
                      href={
                        "/landlords/" +
                        item.id +
                        (review
                          ? "/review"
                          : "?back=" +
                            encodeURIComponent(
                              discoverUrl({ ...filters, cursor }),
                            ))
                      }
                    >
                      <div className="resultDetails">
                        <h3>{displayLandlordName(item.name, item.kind)}</h3>
                        <small>{landlordKind(item.kind)}</small>
                      </div>
                      <div className={styles.location}>
                        <span>
                          {item.city || item.state
                            ? "Rental in " +
                              [item.city, item.state].filter(Boolean).join(", ")
                            : "Rental location unavailable"}
                        </span>
                        {item.location_status &&
                          item.location_status !== "current" && (
                            <small>
                              {label(item.location_status)} relationship
                            </small>
                          )}
                      </div>
                      <div className={styles.activity}>
                        <span>
                          {item.property_count}{" "}
                          {item.property_count === 1
                            ? "property"
                            : "properties"}
                        </span>
                        <small>
                          {item.review_count
                            ? ratingText(item.rating, item.review_count)
                            : "No tenant reviews yet"}
                        </small>
                      </div>
                    </Link>
                    {album && photo && photoProperty && (
                      <div className={styles.rowAlbum}>
                        {featured?.id !== photoProperty.id && (
                          <PropertyPhoto
                            photo={photo}
                            property={photoProperty}
                            linked
                          />
                        )}
                        <div>
                          {photoProperty.relationship_status ===
                            "historical" && (
                            <small>Former {photoProperty.role}</small>
                          )}
                          <Link
                            href={album}
                            aria-label={
                              "View photo album for " +
                              displayLandlordName(item.name, item.kind)
                            }
                          >
                            View photo album
                          </Link>
                        </div>
                      </div>
                    )}
                  </article>
                );
              })}
            </div>
          )}
          {nextHref && (
            <Link className="button light next" href={nextHref}>
              {buildings ? "Next buildings" : "Next profiles"}
            </Link>
          )}
          {buildings && (
            <div className={styles.otherSearch}>
              <h3>Browse landlords by type</h3>
              {groupLinks}
            </div>
          )}
          <div className={styles.directoryLinks}>
            <Link href="/requests?kind=profile">Request a profile</Link>
            <Link href="/contribute">Add a landlord or property</Link>
          </div>
        </section>
        <div id="search-area" className={"discoverySide " + styles.side}>
          <Filters {...filters} />
          <a className={styles.returnLink} href="#directory-results">
            Back to results
          </a>
          {!review && /^[A-Z]{2}$/.test(state) && (
            <Suspense fallback={null}>
              <SponsoredPlacement state={state} city={sponsorCity} />
            </Suspense>
          )}
        </div>
      </div>
    </div>
  );
}
