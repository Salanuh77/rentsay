import type { RentalListing } from "@/lib/models";
import { dateText, safeSource } from "@/lib/format.mjs";

export function RentalListings({ items }: { items: RentalListing[] }) {
  return (
    <ul className="amenityFacts">
      {items.map((listing) => {
        const url = safeSource(listing.url);
        if (!url) return null;
        const rent =
          typeof listing.monthly_usd_cents === "number"
            ? new Intl.NumberFormat("en-US", {
                style: "currency",
                currency: "USD",
                maximumFractionDigits: listing.monthly_usd_cents % 100 ? 2 : 0,
              }).format(listing.monthly_usd_cents / 100) + " / month"
            : "";
        const layout = [
          listing.unit_label,
          typeof listing.bedrooms === "number"
            ? listing.bedrooms === 0
              ? "Studio"
              : listing.bedrooms + " bed"
            : "",
          typeof listing.bathrooms === "number"
            ? listing.bathrooms + " bath"
            : "",
          rent,
        ]
          .filter(Boolean)
          .join(" · ");
        return (
          <li key={listing.id}>
            <a href={url} rel="noreferrer" target="_blank">
              {listing.address || "View listing"}
            </a>
            {layout && <p>{layout}</p>}
            <small>
              {safeSource(listing.source_url) ? (
                <a href={listing.source_url} target="_blank" rel="noreferrer">
                  {listing.source_title || "Listing source"}
                </a>
              ) : (
                listing.source_title
              )}
              {safeSource(listing.source_terms_url) && (
                <>
                  {" "}
                  ·{" "}
                  <a
                    href={listing.source_terms_url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    Source terms
                  </a>
                </>
              )}
              {listing.expires && <> · Expires {dateText(listing.expires)}</>}
            </small>
          </li>
        );
      })}
    </ul>
  );
}
