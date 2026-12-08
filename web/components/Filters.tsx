"use client";
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { LocateFixed } from "lucide-react";
import { states } from "@/lib/states.mjs";
import { discoverUrl } from "@/lib/format.mjs";
export function Filters({
  q,
  state,
  review,
  lat,
  lon,
  radius_km,
}: {
  q: string;
  state: string;
  review: boolean;
  lat: string;
  lon: string;
  radius_km: string;
}) {
  const router = useRouter(),
    [error, setError] = useState(""),
    [radius, setRadius] = useState(radius_km || "25");
  useEffect(() => {
    setRadius(radius_km || "25");
  }, [radius_km]);
  const go = (loc: string) =>
    router.push(
      discoverUrl({
        q,
        state: loc,
        review,
        lat,
        lon,
        radius_km: lat ? radius : "",
      }),
    );
  function nearby() {
    if (!navigator.geolocation) {
      setError(
        "Location is unavailable in this browser. Choose a state below.",
      );
      return;
    }
    setError("Finding your location…");
    navigator.geolocation.getCurrentPosition(
      (p) => {
        setError("");
        router.push(
          discoverUrl({
            q,
            state,
            review,
            lat: String(p.coords.latitude),
            lon: String(p.coords.longitude),
            radius_km: radius,
          }),
        );
      },
      () =>
        setError(
          "Location could not be accessed. You can search by city or ZIP code.",
        ),
      { timeout: 12000 },
    );
  }
  return (
    <aside className="filterCard">
      <h3>Search area</h3>
      <label>
        State
        <select value={state} onChange={(e) => go(e.target.value)}>
          <option value="">All states</option>
          {states.map(([, code, name]) => (
            <option value={code} key={code}>
              {name}
            </option>
          ))}
        </select>
      </label>
      <label>
        Search radius
        <select
          value={radius}
          onChange={(e) => {
            setRadius(e.target.value);
            if (lat)
              router.push(
                discoverUrl({
                  q,
                  state,
                  review,
                  lat,
                  lon,
                  radius_km: e.target.value,
                }),
              );
          }}
        >
          {[5, 10, 25, 50, 100].map((n) => (
            <option key={n} value={n}>
              {n} km
            </option>
          ))}
        </select>
      </label>
      <button className="button light" onClick={nearby}>
        <LocateFixed size={16} />
        Near me
      </button>
      {lat && (
        <button
          className="textBtn"
          onClick={() => router.push(discoverUrl({ q, state, review }))}
        >
          Clear radius search
        </button>
      )}
      {error && <p role="status">{error}</p>}
    </aside>
  );
}
