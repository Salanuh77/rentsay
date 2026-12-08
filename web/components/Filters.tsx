"use client";
import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { LocateFixed } from "lucide-react";
import { states } from "@/lib/states.mjs";
import { discoverUrl } from "@/lib/format.mjs";
export function Filters({
  q,
  state,
  group,
  review,
  lat,
  lon,
  radius_km,
}: {
  q: string;
  state: string;
  group: string;
  review: boolean;
  lat: string;
  lon: string;
  radius_km: string;
}) {
  const router = useRouter(),
    [error, setError] = useState(""),
    [radius, setRadius] = useState(radius_km || "25");
  const [zipOpen, setZipOpen] = useState(false);
  const [zip, setZip] = useState("");
  const [locating, setLocating] = useState(false);
  const attempt = useRef(0);
  useEffect(
    () => () => {
      attempt.current++;
    },
    [],
  );
  useEffect(() => {
    setRadius(radius_km || "25");
  }, [radius_km]);
  const go = (loc: string) =>
    router.push(
      discoverUrl({
        q,
        state: loc,
        group,
        review,
        lat,
        lon,
        radius_km: lat ? radius : "",
      }),
    );
  function searchPoint(latitude: number, longitude: number) {
    setError("");
    setLocating(false);
    setZipOpen(false);
    router.push(
      discoverUrl({
        q,
        review,
        group,
        lat: latitude.toFixed(3),
        lon: longitude.toFixed(3),
        radius_km: radius,
      }),
    );
  }
  function showZip(message: string) {
    setLocating(false);
    setError(message);
    setZipOpen(true);
  }
  function nearby() {
    const ticket = ++attempt.current;
    if (!navigator.geolocation) {
      showZip(
        "This browser cannot share a location. Enter a ZIP code to search nearby.",
      );
      return;
    }
    setLocating(true);
    setError("Finding your location…");
    navigator.geolocation.getCurrentPosition(
      ({ coords }) => {
        if (ticket === attempt.current)
          searchPoint(coords.latitude, coords.longitude);
      },
      (reason) => {
        if (ticket !== attempt.current) return;
        const message =
          reason?.code === 1
            ? "Location permission is blocked. Allow location in site settings or enter a ZIP code."
            : reason?.code === 3
              ? "The location request timed out. Try again or enter a ZIP code."
              : "Location could not be accessed. Enter a ZIP code to search nearby.";
        showZip(message);
      },
      { timeout: 10000, maximumAge: 300000, enableHighAccuracy: false },
    );
  }
  async function findZip(e: React.FormEvent) {
    e.preventDefault();
    const code = zip.trim();
    if (!/^\d{5}$/.test(code)) {
      showZip("Enter a five-digit ZIP code.");
      return;
    }
    const ticket = ++attempt.current;
    setLocating(true);
    setError("Looking up your ZIP area…");
    try {
      const res = await fetch("/geography/2026/" + code.slice(0, 2) + ".json");
      if (!res.ok && res.status !== 404) throw Error("lookup");
      const point = res.ok ? (await res.json())[code] : null;
      if (ticket !== attempt.current) return;
      if (!point) {
        showZip(
          "That ZIP has no mapped area. Try a nearby residential ZIP code.",
        );
        return;
      }
      searchPoint(point[0], point[1]);
    } catch {
      if (ticket === attempt.current)
        showZip("ZIP lookup is temporarily unavailable. Please try again.");
    }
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
                  group,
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
      <button className="button light" onClick={nearby} disabled={locating}>
        <LocateFixed size={16} />
        Near me
      </button>
      {!zipOpen && (
        <button
          type="button"
          className="textBtn"
          onClick={() => {
            attempt.current++;
            showZip("");
          }}
        >
          Use a ZIP code
        </button>
      )}
      {zipOpen && (
        <form onSubmit={findZip} className="nearbyZipForm">
          <label>
            ZIP code
            <input
              type="text"
              inputMode="numeric"
              autoComplete="postal-code"
              pattern="[0-9]{5}"
              maxLength={5}
              required
              value={zip}
              onChange={(e) => setZip(e.target.value)}
              placeholder="Five-digit ZIP"
            />
          </label>
          <button className="button light" disabled={locating}>
            Search near ZIP
          </button>
        </form>
      )}
      {lat && (
        <button
          className="textBtn"
          onClick={() => router.push(discoverUrl({ q, state, group, review }))}
        >
          Clear radius search
        </button>
      )}
      {error && <p role="status">{error}</p>}
    </aside>
  );
}
