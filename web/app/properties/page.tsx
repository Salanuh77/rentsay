import Link from "next/link";
import { Search, MapPin, ArrowRight } from "lucide-react";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";
import type { PropertyAddress } from "@/lib/models";
import { ServiceState } from "@/components/ServiceState";
import { PropertyPhoto } from "@/components/PropertyPhoto";
import { creditedPhotos } from "@/lib/photos.mjs";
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
  if (photosOnly) query.set("has_photo", "1");
  if (cursor) query.set("cursor", cursor);
  const searching = q.length >= 2 || !!state || photosOnly;
  const response = searching
    ? await read<{ items: PropertyAddress[]; next_cursor: string | null }>(
        "/properties?" + query,
      )
    : null;
  return (
    <div className="frame contentPage">
      <span className="eyebrow">
        <i className="stroke" />
        Rental property records
      </span>
      <h1>
        {photosOnly ? "Properties with photos" : "Find a rental property"}
      </h1>
      <p className="lead">
        Look up a rental address to see its documented landlord connections and
        tenant ratings for that property.
      </p>
      <form className="propertySearch formPanel" action="/properties">
        <label>
          Street address, city or ZIP code
          <input
            name="q"
            maxLength={180}
            defaultValue={q}
            placeholder="Enter at least two characters"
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
      {!searching ? (
        <p className="smallNote">
          Search by address or choose a state to browse its property records.
        </p>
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
        <div className="resultList">
          {response.data.items.map((p) => (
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
          ))}
        </div>
      ) : (
        <ServiceState
          title="No matching rental properties"
          message="Try another spelling, city or ZIP code, or submit the rental address for review."
          href="/contribute?mode=property"
          label="Add a rental property"
        />
      )}
      {response?.data?.next_cursor && (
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
      <p className="smallNote">
        <Link href="/contribute?mode=property">Add a landlord or property</Link>
      </p>
    </div>
  );
}
