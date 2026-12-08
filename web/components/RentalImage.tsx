"use client";

import Link from "next/link";
import { useContext, useEffect, useRef, useState } from "react";
import { aerialImageURL, imageryCredit } from "@/lib/aerial.mjs";
import { streetImageURL } from "@/lib/street-image.mjs";
import type { PropertyAddress, PropertyPhoto as Photo } from "@/lib/models";
import { MapsBrowserKey } from "./MapsBrowserKey";
import { PropertyPhoto } from "./PropertyPhoto";
import styles from "./PropertyPhoto.module.css";

type Props = {
  property?: (PropertyAddress & { album_landlord_id?: number | null }) | null;
  photo?: Photo;
  linked?: boolean;
  showAddress?: boolean;
  showAlbum?: boolean;
  thumbnail?: boolean;
  priority?: boolean;
  streetOnly?: boolean;
};

export function RentalImage({
  property,
  photo,
  linked = false,
  showAddress = linked,
  showAlbum,
  thumbnail = false,
  priority,
  streetOnly = false,
}: Props) {
  const key = useContext(MapsBrowserKey);
  const figure = useRef<HTMLElement>(null);
  const [visible, setVisible] = useState(false);
  const [failed, setFailed] = useState<string[]>([]);
  const showPhoto = property && photo && !failed.includes(photo.url);
  const street = streetImageURL(property, key, thumbnail);
  const aerial =
    property && !streetOnly
      ? aerialImageURL(
          { state: property.state, lat: property.lat, lon: property.lon },
          thumbnail,
        )
      : null;
  const isStreet = !!street && !failed.includes(street);
  const src = isStreet
    ? street
    : aerial && !failed.includes(aerial)
      ? aerial
      : null;
  const fail = (url: string) =>
    setFailed((previous) =>
      previous.includes(url) ? previous : [...previous, url],
    );

  useEffect(() => {
    if (visible || showPhoto || !isStreet || !figure.current) return;
    // Only contact Google when this particular rental image enters the viewport.
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) {
        setVisible(true);
        observer.disconnect();
      }
    });
    observer.observe(figure.current);
    return () => observer.disconnect();
  }, [visible, showPhoto, isStreet]);

  if (showPhoto)
    return (
      <PropertyPhoto
        property={property}
        photo={photo}
        linked={linked}
        showAddress={showAddress}
        showAlbum={showAlbum}
        thumbnail={thumbnail}
        priority={priority}
        onUnavailable={() => fail(photo.url)}
      />
    );
  if (streetOnly && !src) return null;

  const place = property?.address || "";
  const alt = isStreet
    ? "Street View near " + place
    : "Overhead photograph of the area around " + place;
  const image = !src ? (
    <span className="photoUnavailable">No image available</span>
  ) : !isStreet || visible ? (
    <img
      key={src}
      src={src}
      alt={alt}
      loading={isStreet || priority ? "eager" : "lazy"}
      decoding="async"
      referrerPolicy={
        isStreet ? "strict-origin-when-cross-origin" : "no-referrer"
      }
      onError={() => fail(src)}
      ref={(node) => {
        if (node?.complete && node.naturalWidth === 0) fail(src);
      }}
    />
  ) : null;
  const frameClass = "photoFrame " + styles.rentalFrame;
  return (
    <figure
      ref={figure}
      className={"propertyPhoto " + styles.rentalImage}
      aria-label="Rental property image"
    >
      {linked && property ? (
        <Link
          prefetch={false}
          href={"/properties/" + property.id}
          className={frameClass}
          aria-label={"View rental at " + place}
        >
          {image}
        </Link>
      ) : (
        <div className={frameClass}>{image}</div>
      )}
      <figcaption>
        {src && (
          <strong className={styles.kind}>
            {isStreet ? "Street View near" : "Aerial view"}
          </strong>
        )}
        {property && linked && showAddress && (
          <Link
            prefetch={false}
            className="photoAddress"
            href={"/properties/" + property.id}
          >
            {place}
            <span>
              {[property.city, property.state].filter(Boolean).join(", ")}
            </span>
          </Link>
        )}
        {isStreet && (!linked || !showAddress) && (
          <span className={styles.vicinity}>{place}</span>
        )}
        {src &&
          (isStreet ? (
            <span className={styles.google} translate="no">
              Google Maps
            </span>
          ) : (
            <a
              className="photoCredit"
              href={imageryCredit}
              target="_blank"
              rel="noreferrer"
            >
              USDA NAIP via USGS
            </a>
          ))}
      </figcaption>
    </figure>
  );
}
