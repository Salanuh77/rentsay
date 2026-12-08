"use client";

import { useEffect, useState } from "react";
import { ArrowUpRight, MapPin, PersonStanding } from "lucide-react";

type Location = { address: string; city: string; state: string; zip?: string; lat?: number | null; lon?: number | null };
type View = "place" | "streetview";

export function StreetView({ property, embedKey }: { property: Location; embedKey?: string }) {
  const [view, setView] = useState<View | null>(null);
  const [ready, setReady] = useState(false);
  useEffect(() => setReady(true), []);
  const { address, city, state, zip, lat, lon } = property;
  const point = typeof lat === "number" && Number.isFinite(lat) && Math.abs(lat) <= 90 &&
    typeof lon === "number" && Number.isFinite(lon) && Math.abs(lon) <= 180 ? lat + "," + lon : "";
  const place = [address, city, state, zip, "USA"].filter(Boolean).join(", ");
  const maps = "https://www.google.com/maps/search/?" + new URLSearchParams({ api: "1", query: place });
  const panorama = "https://www.google.com/maps/@?" + new URLSearchParams({ api: "1", map_action: "pano", viewpoint: point });
  const embed = new URLSearchParams({ key: embedKey || "" });
  if (view === "streetview") {
    embed.set("location", point);
    embed.set("source", "outdoor");
  } else {
    embed.set("q", place);
  }

  return (
    <section className="rentalMap" aria-label={"Street imagery near " + address} id="location">
      <h2>Map and Street View</h2>
      <p className="muted">{point ? "Explore the address and the nearest available outdoor panorama." : "Find this address on Google Maps. Street View needs a confirmed map location."}</p>
      {embedKey && <div className="rentalMapModes" aria-label="Google map views">
        <button type="button" disabled={!ready} aria-pressed={view === "place"} onClick={() => setView("place")}><MapPin size={16} />Show property map</button>
        {point && <button type="button" disabled={!ready} aria-pressed={view === "streetview"} onClick={() => setView("streetview")}><PersonStanding size={17} />Show nearby street view</button>}
      </div>}
      {embedKey && view && <iframe key={view} title={view === "place" ? "Google map of " + address : "Google street panorama near " + address}
        allowFullScreen referrerPolicy="strict-origin-when-cross-origin"
        src={"https://www.google.com/maps/embed/v1/" + view + "?" + embed} />}
      <div className="rentalMapLinks"><a href={maps} target="_blank" rel="noreferrer">Open address in Google Maps <ArrowUpRight size={14} /></a>
        {point && <a href={panorama} target="_blank" rel="noreferrer">Open nearby street view in Google Maps <ArrowUpRight size={14} /></a>}</div>
    </section>
  );
}
