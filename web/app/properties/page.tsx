import Link from "next/link";
import { Search, MapPin, ArrowRight } from "lucide-react";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";
import type { PropertyAddress } from "@/lib/models";
import { ServiceState } from "@/components/ServiceState";
import { PropertyPhoto } from "@/components/PropertyPhoto";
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
  }>;
}) {
  const params = await searchParams;
  const q = String(params.q || "").trim(),
    state = String(params.state || ""),
    cursor = String(params.cursor || "");
  const query = new URLSearchParams({ q, state, limit: "24" });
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
  }>(searching ? "/properties?" + query : "/properties?has_photo=1&limit=4");
  return (
    <div className={"frame contentPage " + styles.page}>
      <div className={styles.panel}>
        <span className="eyebrow">
          <i className="stroke" />
          Building lookup
        </span>
        <h1>
          {photosOnly ? "Properties with photos" : "Find a rental property"}
        </h1>
        <p className="lead">
          See who owns or manages a building, then explore tenant ratings for
          the address.
        </p>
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
          <button className="button dark">
            <Search size={16} />
            Search properties
          </button>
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
          Coverage depends on local rental records.{" "}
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
                      <PropertyPhoto
                        key={p.id}
                        property={p}
                        photo={photo}
                        linked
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
            return photo ? (
              <PropertyPhoto key={p.id} photo={photo} property={p} linked />
            ) : (
              <Link
                key={p.id}
                className="resultCard"
                href={"/properties/" + p.id}
              >
                {p.address}
              </Link>
            );
          })}
        </div>
      ) : response.data.items.length ? (
        <div className={styles.addressList}>
          {response.data.items.map((p) => {
            const photo = creditedPhotos(p.photos)[0];
            if (photo)
              return (
                <div className={styles.addressPhoto} key={p.id}>
                  <PropertyPhoto photo={photo} property={p} linked />
                </div>
              );
            return (
              <Link
                href={"/properties/" + p.id}
                key={p.id}
                className="resultCard"
              >
                <span className="entityIcon">
                  <MapPin size={20} />
                </span>
                <div className="resultDetails">
                  <h3>{p.address}</h3>
                  <p>{[p.city, p.state, p.zip].filter(Boolean).join(" · ")}</p>
                </div>
                <ArrowRight size={18} />
              </Link>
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
      {searching && response?.data?.next_cursor && (
        <Link
          className="button light next"
          href={
            "/properties?" +
            new URLSearchParams({
              q,
              state,
              ...(photosOnly ? { has_photo: "1" } : {}),
              cursor: response.data.next_cursor,
            })
          }
        >
          Next properties <ArrowRight size={16} />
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
