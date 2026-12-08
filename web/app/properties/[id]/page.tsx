import Link from "next/link";
import { notFound } from "next/navigation";
import "./building.css";
import { MessageSquare, Users, MapPin, ArrowLeft, ArrowUpRight, Star } from "lucide-react";
import { read } from "@/lib/server";
import {
  canRateRelationship,
  dateText,
  label,
  safeSource,
} from "@/lib/format.mjs";
import { propertyCategoryLabel } from "@/lib/submissions.mjs";
import type { PropertyProfile } from "@/lib/models";
import { ServiceState } from "@/components/ServiceState";
import { PropertyPhoto } from "@/components/PropertyPhoto";
import { StreetView } from "@/components/StreetView";
import { AerialPhoto } from "@/components/AerialPhoto";
import { creditedPhotos } from "@/lib/photos.mjs";
import type { PropertyPhoto as Photo } from "@/lib/models";
export const metadata = { title: "Rental property record" };
export default async function Page({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ relationship_cursor?: string }>;
}) {
  const { id } = await params;
  if (!/^[1-9]\d*$/.test(id)) notFound();
  const cursor = (await searchParams).relationship_cursor || "";
  const pageQuery = cursor
    ? "?relationship_cursor=" + encodeURIComponent(cursor)
    : "";
  const { data, status } = await read<PropertyProfile>(
    "/properties/" + id + pageQuery,
  );
  if (status === 404) notFound();
  if (!data)
    return (
      <div className="frame contentPage">
        <ServiceState pageHeading />
      </div>
    );
  const photos: Photo[] = creditedPhotos(data.photos);
  return (
    <div className="frame contentPage profile">
      <Link className="back" href="/properties">
        <ArrowLeft size={15} />
        Property records
      </Link>
      <header className="buildingHead">
        <span className="eyebrow">Rental property</span>
        <h1>{data.address}</h1>
        <p>{[data.city, data.state, data.zip].filter(Boolean).join(", ")}</p>
        {data.community_submitted && <small>Includes an approved community contribution.</small>}
      </header>
      <nav className="buildingLinks" aria-label="On this property page">
        <a href="#tenant-experience"><MessageSquare size={16} /> Tenant experience</a>
        <a href="#ownership"><Users size={16} /> Landlords and managers</a>
        <a href="#location"><MapPin size={16} /> Map and Street View</a>
      </nav>
      <div className="buildingMedia">
      <StreetView key={data.id} property={data} embedKey={process.env.MAPS_EMBED_BROWSER_KEY} />
      {photos.length > 0 && (
        <section
          className="profileSection photoSection"
          aria-label="Property photos"
        >
          <h2>Property photos</h2>
          <div className="photoGallery">
            {photos.map((photo, i) => (
              <PropertyPhoto
                key={photo.id}
                photo={photo}
                property={data}
                priority={i === 0}
              />
            ))}
          </div>
        </section>
      )}
      {photos.length === 0 && <AerialPhoto property={data} />}
      </div>
      <section className="profileSection" id="tenant-experience">
        <div className="sectionHead">
          <div>
            <span className="eyebrow">
              <i className="stroke" />
              Tenant experience
            </span>
            <h2>Property ratings</h2>
          </div>
        </div>
        {data.scores?.length ? (
          <>
            <p className="muted">
              Published tenant ratings for this rental. Each category uses a
              five-point scale from very poor to excellent.
            </p>
            <dl className="propertyScoreGrid">
              {data.scores.map((s) => (
                <div key={s.category}>
                  <dt>{propertyCategoryLabel(s.category)}</dt>
                  <dd>
                    <Star size={16} />
                    <strong>{Number(s.average).toFixed(1)}</strong> / 5{" "}
                    <small>
                      · {s.count.toLocaleString("en-US")}{" "}
                      {s.count === 1 ? "rating" : "ratings"}
                    </small>
                  </dd>
                </div>
              ))}
            </dl>
          </>
        ) : (
          <p className="emptyState">No published property ratings yet.</p>
        )}
      </section>
      <section className="profileSection" id="ownership">
        <div className="sectionHead">
          <h2>Landlords and managers</h2>
          <Link
            className="arrowLink"
            href={"/contribute?mode=add-landlord&property=" + id}
          >
            Suggest a landlord <ArrowUpRight size={16} />
          </Link>
        </div>
        {data.relationships?.length ? (
          data.relationships.map((r, index) => {
            const historical = Boolean(
              r.withdrawn_at ||
                (r.effective_to &&
                  Date.parse(r.effective_to) < Date.now() - 86400000),
            );
            const canRate = canRateRelationship(r);
            return (
              <article
                className="propertyRelation"
                key={r.landlord_id + "-" + index}
              >
                <div>
                  <h3>
                    <Link href={"/landlords/" + r.landlord_id}>{r.name}</Link>
                  </h3>
                  <p>
                    {label(r.role)} · {label(r.verification)}
                    {historical ? " · Historical relationship" : ""}
                  </p>
                  {(r.effective_from || r.effective_to) && (
                    <small>
                      Effective{" "}
                      {r.effective_from
                        ? dateText(r.effective_from)
                        : "start unknown"}{" "}
                      –{" "}
                      {r.effective_to
                        ? dateText(r.effective_to)
                        : "end unknown"}
                    </small>
                  )}
                  {safeSource(r.source_url) && (
                    <p>
                      <a
                        href={safeSource(r.source_url)!}
                        rel="noreferrer"
                        target="_blank"
                      >
                        {r.source_title || "Publisher source"}{" "}
                        <ArrowUpRight size={13} />
                      </a>
                    </p>
                  )}
                </div>
                {canRate && (
                  <Link
                    className="button light"
                    href={
                      "/landlords/" + r.landlord_id + "/review?property=" + id
                    }
                  >
                    Review this rental
                  </Link>
                )}
              </article>
            );
          })
        ) : (
          <p className="muted">
            No documented landlord relationship is available for this address.
          </p>
        )}
        {data.next_relationship_cursor && (
          <Link
            className="arrowLink"
            href={
              "/properties/" +
              id +
              "?relationship_cursor=" +
              encodeURIComponent(data.next_relationship_cursor)
            }
          >
            More relationships
          </Link>
        )}
      </section>
      {photos.length > 0 && <AerialPhoto property={data} />}
    </div>
  );
}
