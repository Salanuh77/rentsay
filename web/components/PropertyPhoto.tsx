"use client";

import Link from "next/link";
import { useState } from "react";
import type { PropertyAddress, PropertyPhoto as Photo } from "@/lib/models";
import { safeSource } from "@/lib/format.mjs";

export function PropertyPhoto({
  property,
  photo,
  linked = false,
  priority = false,
}: {
  property: PropertyAddress;
  photo: Photo;
  linked?: boolean;
  priority?: boolean;
}) {
  const [failedURL, setFailedURL] = useState("");
  const alt = photo.caption || "Photograph of " + property.address;
  const image =
    failedURL === photo.url ? (
      <span className="photoUnavailable">Photograph unavailable</span>
    ) : (
      <img
        ref={(node) => {
          if (node?.complete && node.naturalWidth === 0)
            setFailedURL(photo.url);
        }}
        src={photo.url}
        alt={alt}
        loading={priority ? "eager" : "lazy"}
        decoding="async"
        fetchPriority={priority ? "high" : "auto"}
        referrerPolicy="no-referrer"
        onError={() => setFailedURL(photo.url)}
      />
    );
  return (
    <figure className="propertyPhoto">
      {linked ? (
        <Link
          className="photoFrame"
          href={"/properties/" + property.id}
          aria-label={"View property at " + property.address}
        >
          {image}
        </Link>
      ) : (
        <div className="photoFrame">{image}</div>
      )}
      <figcaption>
        {linked && (
          <Link className="photoAddress" href={"/properties/" + property.id}>
            {property.address}
            <span>
              {[property.city, property.state].filter(Boolean).join(", ")}
            </span>
          </Link>
        )}
        <span className="photoCredit">
          <a
            href={photo.source_url}
            target="_blank"
            rel="noreferrer"
            aria-label={"Photo source and credit: " + photo.attribution}
          >
            {photo.attribution}
          </a>
          <span aria-hidden="true"> · </span>
          <a
            href={photo.license_url}
            target="_blank"
            rel="noreferrer"
            aria-label={"Photo license: " + photo.license}
          >
            {photo.license}
          </a>
          {safeSource(photo.address_evidence_url)?.startsWith("https://") && (
            <>
              {" "}
              ·{" "}
              <a
                href={photo.address_evidence_url}
                target="_blank"
                rel="noreferrer"
              >
                Address evidence
              </a>
            </>
          )}
        </span>
      </figcaption>
    </figure>
  );
}
