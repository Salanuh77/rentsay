"use client";

import Link from "next/link";
import { useState } from "react";
import type { PropertyAddress, PropertyPhoto as Photo } from "@/lib/models";
import { safeSource } from "@/lib/format.mjs";
import { thumbnailURL } from "@/lib/portfolio-album.mjs";
import styles from "./PropertyPhoto.module.css";

export function PropertyPhoto({
  property,
  photo,
  linked = false,
  priority = false,
  showAlbum = false,
  thumbnail = false,
  showAddress = linked,
  onUnavailable,
}: {
  property: PropertyAddress & { album_landlord_id?: number | null };
  photo: Photo;
  linked?: boolean;
  priority?: boolean;
  showAlbum?: boolean;
  thumbnail?: boolean;
  showAddress?: boolean;
  onUnavailable?: () => void;
}) {
  const [failedURL, setFailedURL] = useState("");
  const alt = photo.caption || "Photograph of " + property.address;
  const image =
    failedURL === photo.url ? (
      <span className="photoUnavailable">Photograph unavailable</span>
    ) : (
      <img
        ref={(node) => {
          if (node?.complete && node.naturalWidth === 0) {
            setFailedURL(photo.url);
            onUnavailable?.();
          }
        }}
        src={thumbnail ? thumbnailURL(photo.url) : photo.url}
        alt={alt}
        loading={priority ? "eager" : "lazy"}
        decoding="async"
        fetchPriority={priority ? "high" : "auto"}
        referrerPolicy="no-referrer"
        onError={() => { setFailedURL(photo.url); onUnavailable?.(); }}
      />
    );
  return (
    <figure className="propertyPhoto" aria-label="Rental property image">
      {linked ? (
        <Link
          className="photoFrame"
          href={"/properties/" + property.id}
          prefetch={false}
          aria-label={"View property at " + property.address}
        >
          {image}
        </Link>
      ) : (
        <div className="photoFrame">{image}</div>
      )}
      <figcaption>
        {thumbnail && <strong className={styles.kind}>Building photo</strong>}
        {linked && showAddress && (
          <Link className="photoAddress" href={"/properties/" + property.id} prefetch={false}>
            {property.address}
            <span>
              {[property.city, property.state].filter(Boolean).join(", ")}
            </span>
          </Link>
        )}
        <span className={"photoCredit " + styles.credits}>
          <span>
            Photo by{" "}
            <a
              href={photo.source_url}
              target="_blank"
              rel="noreferrer"
              aria-label={"Photo source and credit: " + photo.attribution}
            >
              {photo.attribution}
            </a>
          </span>
          <a
            href={photo.license_url}
            target="_blank"
            rel="noreferrer"
            aria-label={"Photo license: " + photo.license}
          >
            {photo.license}
          </a>
          {safeSource(photo.address_evidence_url)?.startsWith("https://") && (
            <a
              href={photo.address_evidence_url}
              target="_blank"
              rel="noreferrer"
            >
              Address evidence
            </a>
          )}
        </span>
        {showAlbum && linked && !!property.album_landlord_id && (
          <Link
            className={styles.albumLink}
            href={"/landlords/" + property.album_landlord_id + "/photos"}
            aria-label={"View landlord photo album for " + property.address}
          >
            View landlord photo album
          </Link>
        )}
      </figcaption>
    </figure>
  );
}
