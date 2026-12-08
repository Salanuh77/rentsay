"use client";

import { useState } from "react";
import { aerialImageURL, imageryCredit, imageryService } from "@/lib/aerial.mjs";

type Location = { address: string; state: string; lat?: number | null; lon?: number | null; coordinate_precision?: string | null; coordinate_source_url?: string | null };

export function AerialPhoto({ property }: { property: Location }) {
  const image = aerialImageURL({ state: property.state, lat: property.lat, lon: property.lon });
  const [failed, setFailed] = useState<string | null>(null);
  if (!image) return null;
  return (
    <figure style={{ margin: "1.25rem 0", maxWidth: 480 }}>
      {failed !== image ? (
        <img src={image} width={480} height={270} loading="lazy"
          ref={node => {
            // A server-rendered image can finish failing before React installs onError.
            if (node?.complete && node.currentSrc && node.naturalWidth === 0) setFailed(image);
          }}
          style={{ display: "block", width: "100%", height: "auto", borderRadius: 8 }}
          alt={`Overhead photograph of the area around ${property.address}`}
          referrerPolicy="no-referrer" onError={() => setFailed(image)} />
      ) : <p className="muted">Aerial photography is temporarily unavailable.</p>}
      <figcaption style={{ fontSize: "0.85rem", marginTop: "0.45rem" }}>
        Aerial view near {property.address}.{" "}
        <a href={imageryCredit} target="_blank" rel="noreferrer">USDA NAIP</a>
        {" · "}<a href={imageryService} target="_blank" rel="noreferrer">USGS The National Map</a>
        {property.coordinate_precision === "tax_lot" && <> · Centered on the <a href="https://data.cityofnewyork.us/d/64uk-42ks" target="_blank" rel="noreferrer">NYC tax lot</a></>}
      </figcaption>
    </figure>
  );
}
