"use client";

import { useEffect, useState } from "react";

type Location = { address: string; lat?: number | null; lon?: number | null };
export function StreetView({ property, embedKey }: { property: Location; embedKey?: string }) {
  const [opened, setOpened] = useState(false);
  const [ready, setReady] = useState(false);
  useEffect(() => setReady(true), []);
  const {lat, lon} = property;
  if (typeof lat !== "number" || typeof lon !== "number" || !Number.isFinite(lat) || !Number.isFinite(lon)) return null;
  const point = lat + "," + lon;
  const maps = "https://www.google.com/maps/@" + "?" + new URLSearchParams({api:"1",map_action:"pano",viewpoint:point});
  return (
    <section className="streetImagery" aria-label={"Street imagery near " + property.address}>
      {embedKey && !opened
        ? <button type="button" className="button light" disabled={!ready} onClick={() => setOpened(true)}>Show nearby street view</button>
        : null}
      {embedKey && opened && <iframe title={"Google street panorama near " + property.address}
        width="480" height="300" allowFullScreen referrerPolicy="strict-origin-when-cross-origin"
        src={"https://www.google.com/maps/embed/v1/streetview?" + new URLSearchParams({key:embedKey,location:point,source:"outdoor"})} />}
      {(!embedKey || opened) && <a href={maps} target="_blank" rel="noreferrer">Open nearby street view in Google Maps</a>}
    </section>
  );
}
