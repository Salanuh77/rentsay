import Link from "next/link";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";
import type { PropertyAddress } from "@/lib/models";
import { ServiceState } from "@/components/ServiceState";
import { RentalImage } from "@/components/RentalImage";
import { creditedPhotos } from "@/lib/photos.mjs";
import {
  propertySearchContext,
  propertySearchUrl,
  contributionUrl,
} from "@/lib/submissions.mjs";
import { PropertySearchCoverage } from "@/components/PropertySearchCoverage";
import styles from "./search.module.css";
export const metadata = { title: "Find a rental property" };
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{
    q?: string;
    state?: string;
    cursor?: string;
    has_photo?: string;
    match?: string;
  }>;
}) {
  const params = await searchParams;
  const q = String(params.q || "").trim(),
    state = String(params.state || ""),
    cursor = String(params.cursor || "");
  const query = new URLSearchParams({ q, state, limit: "24" });
  const broad = params.match === "contains";
  if (q && !broad) query.set("match", "street");
  const photosOnly = params.has_photo === "1";
  const coverageState = states.find(([, code]) => code === state);
  const searchContext = propertySearchContext({
    from: "property-search",
    q,
    state,
    has_photo: params.has_photo,
  });
  if (photosOnly) query.set("has_photo", "1");
  if (cursor) query.set("cursor", cursor);
  const searching = q.length >= 2 || !!state || photosOnly;
  const response = await read<{
    items: PropertyAddress[];
    next_cursor: string | null;
    match?: string;
  }>(searching ? "/properties?" + query : "/properties?has_photo=1&limit=4");
  return (
    <div className={"frame contentPage " + styles.page}>
      <div className={styles.panel}>
        <h1>
          {photosOnly ? "Properties with photos" : "Find a rental property"}
        </h1>
        <form className="propertySearch formPanel" action="/properties">
          <label>
            Street address, city or ZIP code
            <input
              name="q"
              maxLength={180}
              defaultValue={q}
              placeholder="Enter a street address, city or ZIP"
            />
          </label>
          <label>
            State
            <select name="state" defaultValue={state}>
              <option value="">All states</option>
              {states.map(([, code, name]) => (
                <option key={code} value={code}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <button className="button dark">Search properties</button>
          <label className="photoCheckbox">
            <input
              type="checkbox"
              name="has_photo"
              value="1"
              defaultChecked={photosOnly}
            />{" "}
            Only properties with photos
          </label>
        </form>
      </div>
      {(!response?.data || response.data.items.length > 0) && (
        <p className="smallNote">
          <Link href="/rentals">Rental listings and vacancy reports</Link>{" · "}
          <Link href={coverageState ? "/coverage/" + state : "/coverage"}>
            {coverageState
              ? "View sources for " + coverageState[2]
              : "Compare coverage by state"}
          </Link>
        </p>
      )}
      {!searching ? (
        q ? (
          <p className="smallNote">
            Enter at least two characters or choose a state to search.
          </p>
        ) : (
          !!response.data?.items.length && (
            <section
              className={styles.examples}
              aria-labelledby="photographed-buildings"
            >
              <h2 id="photographed-buildings">
                Explore photographed buildings
              </h2>
              <div className="photoDirectory">
                {response.data.items.map((p) => {
                  const photo = creditedPhotos(p.photos)[0];
                  return (
                    photo && (
                      <RentalImage
                        key={p.id}
                        property={p}
                        photo={photo}
                        linked
                        showAlbum
                      />
                    )
                  );
                })}
              </div>
            </section>
          )
        )
      ) : response?.status === 400 ? (
        <ServiceState
          title="Check your property search"
          message="Choose a listed state or enter an address, city or ZIP code of up to 180 characters."
          href="/properties"
          label="Reset property search"
        />
      ) : !response?.data ? (
        <ServiceState />
      ) : photosOnly && response.data.items.length ? (
        <div className="photoDirectory">
          {response.data.items.map((p) => {
            const photo = creditedPhotos(p.photos)[0];
            return (
              <RentalImage
                key={p.id}
                photo={photo}
                property={p}
                linked
                showAlbum
              />
            );
          })}
        </div>
      ) : response.data.items.length ? (
        <div className={styles.addressList}>
          {response.data.items.map((p) => {
            const photo = creditedPhotos(p.photos)[0];
            return (
                <div className={styles.addressPhoto} key={p.id}>
                  <RentalImage photo={photo} property={p} linked showAlbum thumbnail />
                </div>
              );
          })}
        </div>
      ) : (
        <>
          <ServiceState
            title={
              photosOnly
                ? "No matching photographed properties"
                : "No matching rental properties"
            }
            message={
              photosOnly
                ? "Some indexed rentals have no published photograph. Check all property records for this area."
                : "This search found no indexed rental address. Try another spelling or send the missing property for review."
            }
            href={
              photosOnly
                ? propertySearchUrl({ q, state })
                : contributionUrl("property", null, null, searchContext)
            }
            label={
              photosOnly
                ? "Search all property records"
                : "Report a missing property"
            }
          />
          <PropertySearchCoverage state={state} />
        </>
      )}
      {response?.data?.match === "street" && (
        <Link className="textBtn" href={"/properties?" + new URLSearchParams({q,state,match:"contains",...(photosOnly ? {has_photo:"1"} : {})})}>
          Search anywhere in addresses
        </Link>
      )}
      {searching && response?.data?.next_cursor && (
        <Link
          className="button light next"
          href={
            "/properties?" +
            new URLSearchParams({
              q,
              state,
              ...(photosOnly ? { has_photo: "1" } : {}),
              ...(broad ? {match:"contains"} : {}),
              cursor: response.data.next_cursor,
            })
          }
        >
          Next properties
        </Link>
      )}
      {(!response?.data || response.data.items.length > 0) && (
        <p className="smallNote">
          <Link href="/contribute?mode=property">
            Add a landlord or property
          </Link>
        </p>
      )}
    </div>
  );
}
