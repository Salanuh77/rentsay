import Link from "next/link";
import { AerialPhoto } from "./AerialPhoto";
import { PropertyPhoto } from "./PropertyPhoto";
import { aerialImageURL } from "@/lib/aerial.mjs";
import type { loadAlbum } from "@/lib/portfolio-album-data";
import styles from "./portfolio-album.module.css";

export function PortfolioAlbumPreview({
  id,
  album,
}: {
  id: string;
  album: Awaited<ReturnType<typeof loadAlbum>>;
}) {
  const row = album.data?.items[0];
  const href = "/landlords/" + id + "/photos";
  if (!row)
    return (
      <section className={styles.previewEmpty} aria-label="Portfolio photos">
        <strong>Portfolio photos</strong>
        <span>
          {album.data
            ? "No property photos or mapped views are available."
            : "Photo coverage is temporarily unavailable."}
        </span>
        <Link href={href}>View album</Link>
      </section>
    );
  const exact = "url" in row;
  const hasAerial = !exact && Boolean(aerialImageURL(row));
  return (
    <section className={styles.preview} aria-label="Portfolio photos">
      {(exact || hasAerial) && (
        <div className={styles.previewImage}>
          {exact ? (
            <PropertyPhoto
              photo={row}
              property={{ ...row, id: row.property_id }}
              priority
            />
          ) : (
            <AerialPhoto property={row} />
          )}
        </div>
      )}
      <div className={styles.previewText}>
        <h2>{exact ? "Portfolio photos" : "Mapped property views"}</h2>
        <Link href={"/properties/" + row.property_id}>{row.address}</Link>
        <span>
          {[row.city, row.state].filter(Boolean).join(", ")} ·{" "}
          {row.relationship_status === "historical" ? "Historical" : "Current"}{" "}
          relationship
        </span>
        {!exact && <span>No exact property photo is available.</span>}
        <Link className={styles.primaryLink} href={href}>
          {exact ? "Open photo album" : "Explore mapped views"}{" "}
          <span aria-hidden="true">→</span>
        </Link>
      </div>
    </section>
  );
}
