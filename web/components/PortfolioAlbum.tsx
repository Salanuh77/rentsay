"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { PropertyPhoto } from "./PropertyPhoto";
import { AerialPhoto } from "./AerialPhoto";
import { RentalImage } from "./RentalImage";
import { StreetView } from "./StreetView";
import {
  addressGroups,
  albumItems,
  thumbnailURL,
} from "@/lib/portfolio-album.mjs";
import { aerialImageURL } from "@/lib/aerial.mjs";
import { label, safeSource } from "@/lib/format.mjs";
import type {
  AlbumItem,
  AlbumMode,
  AlbumPage,
  AlbumScope,
} from "@/lib/portfolio-album-data";
import styles from "./portfolio-album.module.css";

export function PortfolioAlbum({
  first,
  mode,
  scope,
  initialPhoto,
  embedKey,
  checkedPhotos,
}: {
  first: AlbumPage;
  mode: AlbumMode;
  scope: AlbumScope;
  initialPhoto?: number;
  embedKey?: string;
  checkedPhotos: boolean;
}) {
  const [rows, setRows] = useState(first.items);
  const [cursor, setCursor] = useState(first.next_cursor);
  const [selected, select] = useState(
    Math.max(
      0,
      first.items.findIndex((p) => p.id === initialPhoto),
    ),
  );
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const request = useRef<AbortController | null>(null);
  const groups = useMemo(
    () => addressGroups(rows) as { property: AlbumItem; indices: number[] }[],
    [rows],
  );
  useEffect(() => () => request.current?.abort(), []);

  async function more(advance: boolean) {
    if (!cursor || request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setLoading(true);
    setFailed(false);
    try {
      const params = new URLSearchParams({ limit: "12", scope, cursor });
      const response = await fetch(
        "/api/landlords/" + first.landlord_id + "/" + mode + "?" + params,
        { signal: controller.signal, cache: "no-store" },
      );
      if (!response.ok) throw Error();
      const page: AlbumPage = await response.json();
      const seen = new Set(rows.map((row) => row.id));
      const additions = (albumItems(page.items, mode) as AlbumItem[]).filter(
        (row) => !seen.has(row.id),
      );
      if (page.next_cursor === cursor) throw Error();
      setRows([...rows, ...additions]);
      setCursor(page.next_cursor);
      if (advance && additions.length)
        select((index) => (index === rows.length - 1 ? rows.length : index));
    } catch {
      if (!controller.signal.aborted) setFailed(true);
    } finally {
      if (!controller.signal.aborted) setLoading(false);
      request.current = null;
    }
  }

  const current = rows[selected];
  const isPhotos = mode === "photos";
  const itemName = isPhotos ? "Photo" : "Address";
  function next() {
    if (selected < rows.length - 1) select(selected + 1);
    else void more(true);
  }
  if (!current)
    return (
      <div className={styles.empty}>
        <h2>
          {scope === "all"
            ? "No imagery available"
            : "No imagery for these relationships"}
        </h2>
        <p>
          {checkedPhotos
            ? "No matched photographs or mapped properties are available in this selection."
            : "No properties with confirmed map coordinates are available in this selection."}
        </p>
        {cursor && (
          <button
            type="button"
            disabled={loading}
            className={styles.more}
            onClick={() => more(false)}
          >
            Load more
          </button>
        )}
        {failed && <p role="alert">Couldn’t load the next page. Try again.</p>}
        <Link href={"/landlords/" + first.landlord_id + "#portfolio"}>
          View property relationships
        </Link>
      </div>
    );
  return (
    <div className={styles.albumGrid}>
      <section
        className={styles.viewer}
        aria-label={
          isPhotos ? "Property photo viewer" : "Mapped property viewer"
        }
        tabIndex={0}
        onKeyDown={(e) => {
          if (
            e.altKey ||
            e.ctrlKey ||
            e.metaKey ||
            e.shiftKey ||
            (!isPhotos && e.target !== e.currentTarget)
          )
            return;
          if (e.key === "ArrowRight") {
            e.preventDefault();
            next();
          }
          if (e.key === "ArrowLeft") {
            e.preventDefault();
            select(Math.max(0, selected - 1));
          }
        }}
      >
        <div className={styles.viewerBar}>
          <span aria-live="polite">
            {itemName} {selected + 1}
            {cursor ? "" : " of " + rows.length}
          </span>
          <div className={styles.controls}>
            <button
              type="button"
              aria-label={"Previous " + itemName.toLowerCase()}
              disabled={selected === 0}
              onClick={() => select(selected - 1)}
            >
              ←
            </button>
            <button
              type="button"
              aria-label={"Next " + itemName.toLowerCase()}
              disabled={loading || (selected === rows.length - 1 && !cursor)}
              onClick={next}
            >
              →
            </button>
          </div>
        </div>
        <div className={styles.place} aria-live="polite">
          <h2>
            <Link href={"/properties/" + current.property_id}>
              {current.address}
            </Link>
          </h2>
          <p>
            {[current.city, current.state, current.zip]
              .filter(Boolean)
              .join(", ")}{" "}
            · {label(current.role)} · {label(current.relationship_status)}{" "}
            relationship
          </p>
        </div>
        {"url" in current ? (
          <div className={styles.fullPhoto}>
            <PropertyPhoto
              photo={current}
              property={{ ...current, id: current.property_id }}
              priority
            />
            {current.caption && <p>{current.caption}</p>}
          </div>
        ) : (
          <div className={styles.mapped} key={current.property_id}>
            <RentalImage property={{...current, id: current.property_id}} streetOnly />
            <h3>Overhead imagery</h3>
            {aerialImageURL(current) ? (
              <AerialPhoto property={current} />
            ) : (
              <p>Overhead imagery is unavailable for this location.</p>
            )}
            {safeSource(current.coordinate_source_url) && (
              <a
                href={safeSource(current.coordinate_source_url)!}
                target="_blank"
                rel="noreferrer"
              >
                Coordinate source
              </a>
            )}
            <StreetView property={current} embedKey={embedKey} />
          </div>
        )}
      </section>
      <aside className={styles.index} aria-label="Album address index">
        <h2>Addresses</h2>
        <div className={styles.addresses}>
          {groups.map(({ property, indices }) => (
            <div className={styles.addressEntry} key={property.property_id}>
              <Link href={"/properties/" + property.property_id}>
                {property.address}
              </Link>
              <small>
                {property.city}, {property.state}
              </small>
              <div className={styles.choices}>
                {indices.map((index) => {
                  const row = rows[index];
                  return (
                    <button
                      key={row.id}
                      className={styles.choice}
                      aria-pressed={selected === index}
                      aria-label={
                        isPhotos
                          ? "Show photo " + (index + 1) + " at " + row.address
                          : "Show mapped views at " + row.address
                      }
                      onClick={() => select(index)}
                    >
                      {"url" in row ? (
                        <img
                          src={thumbnailURL(row.url)}
                          alt=""
                          loading="lazy"
                          decoding="async"
                          referrerPolicy="no-referrer"
                          onError={(e) => {
                            e.currentTarget.hidden = true;
                          }}
                        />
                      ) : (
                        "View imagery"
                      )}
                      {isPhotos && <span>{index + 1}</span>}
                    </button>
                  );
                })}
              </div>
            </div>
          ))}
        </div>
        {cursor && (
          <button
            className={styles.more}
            disabled={loading}
            onClick={() => more(false)}
          >
            {loading
              ? "Loading…"
              : "Load more " + (isPhotos ? "photos" : "addresses")}
          </button>
        )}
        {failed && <p role="alert">Couldn’t load the next page. Try again.</p>}
      </aside>
    </div>
  );
}
