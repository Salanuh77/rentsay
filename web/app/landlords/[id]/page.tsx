import Link from "next/link";
import { notFound } from "next/navigation";
import {
  ArrowLeft,
  ArrowUpRight,
  MapPin,
  Star,
  PencilLine,
  ShieldCheck,
} from "lucide-react";
import { PortfolioMap } from "@/components/PortfolioMap";
import { PortfolioAlbumPreview } from "@/components/PortfolioAlbumPreview";
import { loadAlbum } from "@/lib/portfolio-album-data";
import { ResponseForm } from "@/components/ResponseForm";
import { ServiceState } from "@/components/ServiceState";
import { read } from "@/lib/server";
import {
  canReview,
  dateText,
  label,
  landlordKind,
  ratingText,
  safeSource,
} from "@/lib/format.mjs";
import type { Profile } from "@/lib/models";
import { propertyCategoryLabel } from "@/lib/submissions.mjs";
import { RentalListings } from "@/components/RentalListings";
import { RentalReportDetails } from "@/components/RentalReports";
export default async function Page({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{
    property_cursor?: string;
    review_cursor?: string;
    back?: string;
  }>;
}) {
  const { id } = await params;
  if (!/^\d+$/.test(id)) notFound();
  const p = await searchParams;
  const back = /^\/discover(?:\?|$)/.test(p.back || "") ? p.back! : "/discover";
  const query = new URLSearchParams();
  if (p.property_cursor) query.set("property_cursor", p.property_cursor);
  if (p.review_cursor) query.set("review_cursor", p.review_cursor);
  const [{ data, status }, linked, album] = await Promise.all([
    read<Profile>("/landlords/" + id + "?" + query),
    read<{ items: { id: number; name: string; kind: string }[] }>(
      "/landlords/" + id + "/linked",
    ),
    loadAlbum(id, "photos", "all", 1),
  ]);
  if (status === 404) notFound();
  if (!data)
    return (
      <div className="frame contentPage">
        <ServiceState pageHeading />
      </div>
    );
  const cursor = (key: string, value: string, hash: string) => {
    const qs = new URLSearchParams(query);
    qs.set(key, value);
    qs.set("back", back);
    return "/landlords/" + id + "?" + qs + "#" + hash;
  };
  const reports = data.rental_reports ?? [];
  const hasRentals = reports.length > 0 || !!data.listings?.length;
  return (
    <div className="frame contentPage profile">
      <Link href={back} className="back">
        <ArrowLeft size={15} />
        Landlord directory
      </Link>
      <div className="profileHeader">
        <div>
          <span className="eyebrow">{landlordKind(data.kind)}</span>
          <h1>{data.name}</h1>
          {data.community_submitted && (
            <p>Includes an approved community contribution.</p>
          )}
          <span className="ratingLine">
            {data.review_count > 0 && <Star size={16} />}
            {ratingText(data.rating, data.review_count)}
          </span>
        </div>
        {canReview(data) && (
          <Link className="button dark" href={"/landlords/" + id + "/review"}>
            <PencilLine size={16} />
            Write a review
          </Link>
        )}
      </div>
      <PortfolioAlbumPreview id={id} album={album} />
      <nav className="profileTabs" aria-label="Profile sections">
        <a href="#portfolio">Property portfolio</a>
        <a href="#reviews">Tenant reviews</a>
        {hasRentals && <a href="#rentals">Rental information</a>}
        <a href="#records">Public records</a>
      </nav>
      <section id="portfolio" className="profileSection">
        <div className="sectionHead">
          <div>
            <h2>Property portfolio</h2>
          </div>
          <Link
            className="arrowLink"
            href={"/contribute?mode=add-rental&landlord=" + id}
          >
            Suggest a rental property <ArrowUpRight size={15} />
          </Link>
        </div>
        {data.properties?.length > 0 ? (
          <>
            <PortfolioMap properties={data.properties} />
            <div className="propertyList">
              {data.properties.map((r, i) => (
                <article key={r.id + "-" + i} className="propertyRow">
                  <MapPin size={19} />
                  <div>
                    <h3>
                      <Link href={"/properties/" + r.id}>{r.address}</Link>
                    </h3>
                    <p>
                      {[r.city, [r.state, r.zip].filter(Boolean).join(" ")].filter(Boolean).join(", ")}
                    </p>
                    <small>
                      {label(r.role)} ({label(r.verification)})
                      {r.withdrawn_at ? " · Historical relationship" : ""}
                    </small>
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
                  </div>
                  <div className="sourceMeta">
                    {safeSource(r.source_url) && (
                      <a
                        href={safeSource(r.source_url)!}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {r.source_title || "Publisher source"}
                        <ArrowUpRight size={13} />
                      </a>
                    )}
                    <small>Observed {dateText(r.observed_at)}</small>
                  </div>
                </article>
              ))}
            </div>
            {data.next_property_cursor && (
              <Link
                href={cursor(
                  "property_cursor",
                  data.next_property_cursor,
                  "portfolio",
                )}
                className="arrowLink"
              >
                More properties
              </Link>
            )}
          </>
        ) : (
          <p className="muted">
            No documented properties are available on this page.
          </p>
        )}
      </section>
      <section id="reviews" className="profileSection">
        <div className="sectionHead">
          <div>
            <h2>Tenant reviews</h2>
          </div>
          {canReview(data) && (
            <Link href={"/landlords/" + id + "/review"} className="arrowLink">
              Write a review <PencilLine size={15} />
            </Link>
          )}
        </div>
        {data.reviews?.length ? (
          data.reviews.map((r) => (
            <article className="reviewCard" key={r.id}>
              <div className="reviewBy">
                <strong>{r.handle}</strong>
                {r.verified && (
                  <span>
                    <ShieldCheck size={14} />
                    Verified tenancy
                  </span>
                )}
                <small>{dateText(r.created_at)}</small>
              </div>
              <p className="reviewStars"><strong>{r.rating} / 5</strong> landlord rating</p>
              {r.property_id && <p className="reviewRental">Rental reviewed · <Link href={"/properties/" + r.property_id}>
                {r.property ? [r.property.address,r.property.city,r.property.state].filter(Boolean).join(", ") : "View rental address"}
              </Link></p>}
              <p className="reviewBody">{r.body}</p>
              <small>
                {r.would_rent_again
                  ? "Would rent again"
                  : "Would not rent again"}
              </small>
              {r.scores && Object.keys(r.scores).length > 0 && (
                <details>
                  <summary>Category ratings</summary>
                  <ul>
                    {Object.entries(r.scores).map(([key, value]) => (
                      <li key={key}>
                        {label(key)} · {value}/5
                      </li>
                    ))}
                  </ul>
                </details>
              )}
              {r.property_id &&
                r.property_scores &&
                Object.keys(r.property_scores).length > 0 && (
                  <div className="reviewAmenityScores">
                    <strong>Rental property ratings</strong>
                    <ul>
                      {Object.entries(r.property_scores).map(([key, value]) => (
                        <li key={key}>
                          {propertyCategoryLabel(key)} · {value}/5
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              {r.response && (
                <blockquote>
                  <strong>Landlord response</strong>
                  <p>{r.response}</p>
                </blockquote>
              )}
              <div className="reviewLinks">
                <Link
                  href={
                    "/requests?kind=report&landlord=" + id + "&review=" + r.id
                  }
                >
                  Report review
                </Link>
                <Link
                  href={
                    "/requests?kind=dispute&landlord=" + id + "&review=" + r.id
                  }
                >
                  Dispute review
                </Link>
              </div>
              <ResponseForm review={r.id} />
            </article>
          ))
        ) : (
          <div className="emptyState">
            <h3>{data.review_count === 0 ? (canReview(data) ? "Be the first to share a rental experience" : "No tenant reviews yet") : "No more reviews on this page"}</h3>
            <p>
              {canReview(data)
                ? "How was it getting repairs, asking questions or renewing your lease?"
                : "Tenant reviews require evidence of a rental or management relationship."}
            </p>
          </div>
        )}
        {data.next_review_cursor && (
          <Link
            className="arrowLink"
            href={cursor("review_cursor", data.next_review_cursor, "reviews")}
          >
            More reviews
          </Link>
        )}
      </section>
      {hasRentals && (
        <section id="rentals" className="profileSection" aria-labelledby="rental-heading">
          <h2 id="rental-heading">Rental information</h2>
          {!!data.listings?.length && <RentalListings items={data.listings} />}
          {reports.map((building) => (
            <article key={building.id}>
              <h3>
                <Link href={"/properties/" + building.id + "#rentals"}>{building.address}</Link>
                {" · "}{building.city}, {building.state}
              </h3>
              <RentalReportDetails reports={building} />
            </article>
          ))}
          <p className="muted">Confirm current availability and eligibility with the property manager.</p>
        </section>
      )}
      <section id="records" className="profileSection">
        <h2>Public records</h2>
        <div className="recordsGrid">
          <div>
            <h3>Housing violations</h3>
            {data.violations?.length ? (
              data.violations.map((v, i) => (
                <p key={i}>
                  {v.description} · {dateText(v.issued)}
                  {safeSource(v.source_url) && (
                    <>
                      {" "}
                      · <a href={safeSource(v.source_url)!}>Publisher source</a>
                    </>
                  )}
                </p>
              ))
            ) : (
              <p>No official violations are indexed here.</p>
            )}
          </div>
          <div>
            <h3>Rental programs</h3>
            <Link href="/rentals">Browse rental applications and vacancy reports</Link>
          </div>
        </div>
        {linked.data?.items?.length ? (
          <>
            <h3>Linked profiles</h3>
            {linked.data.items.map((l) => (
              <p key={l.id}>
                <Link href={"/landlords/" + l.id}>{l.name}</Link> ·{" "}
                {label(l.kind)}
              </p>
            ))}
          </>
        ) : null}
        <Link
          className="arrowLink"
          href={"/requests?kind=correction&landlord=" + id}
        >
          Request a correction
        </Link>
      </section>
    </div>
  );
}
