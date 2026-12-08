"use client";
import { useEffect, useRef, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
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
  const [ready, setReady] = useState(false);
  const [zip, setZip] = useState("");
  const [busy, setBusy] = useState<"device" | "network" | "zip" | null>(null);
  const searchParams = useSearchParams();
  const radiusRef = useRef(radius);
  const deadline = useRef<ReturnType<typeof setTimeout> | null>(null);
  const attempt = useRef(0);
  function cancel() {
    attempt.current++;
    if (deadline.current !== null) clearTimeout(deadline.current);
    deadline.current = null;
  }
  useEffect(() => {
    setBusy(null);
    setError("");
    return cancel;
  }, [searchParams]);
  function start(method: "device" | "network" | "zip") {
    cancel();
    setBusy(method);
    return attempt.current;
  }
  useEffect(() => {
    radiusRef.current = radius_km || "25";
    setRadius(radiusRef.current);
    setReady(true);
  }, [radius_km]);
  const go = (loc: string) =>
    router.push(
      discoverUrl({
        q,
        state: loc,
        group,
        review,
        has_photo: searchParams.get("has_photo") || "", search: searchParams.get("search") || "",
      }),
    );
  function searchPoint(latitude: number, longitude: number, area?: string) {
    cancel();
    setError("");
    setBusy(null);
    setZipOpen(false);
    router.push(discoverUrl({ q, review, group, lat: latitude.toFixed(3), lon: longitude.toFixed(3), radius_km: radiusRef.current, has_photo: searchParams.get("has_photo") || "", search: searchParams.get("search") || "", area: area || "" }));
  }
  function showZip(message: string) {
    cancel();
    setBusy(null);
    setError(message);
    setZipOpen(true);
  }
  function nearby() {
    if (!navigator.geolocation) {
      showZip("This browser cannot share a location. Use your approximate city or a ZIP code.");
      return;
    }
    const ticket = start("device");
    setError("Finding your location…");
    async function recover(message: string) {
      if (ticket !== attempt.current) return;
      // A timeout can also mean the permission prompt is still open.
      // Automatically use the city fallback only after a positive permission grant.
      const permission = await navigator.permissions?.query({ name: "geolocation" }).catch(() => null);
      if (ticket !== attempt.current) return;
      if (permission?.state === "granted") {
        await approximate();
      } else {
        showZip(message);
      }
    }
    const expired = () => void recover("Your device hasn’t returned a location. Use your approximate city or enter a ZIP code.");
    // Permission prompts and some desktop providers can outlive the API timeout.
    deadline.current = setTimeout(expired, 24000);
    function locate(retry: boolean) {
      navigator.geolocation.getCurrentPosition(
        ({ coords }) => {
          if (ticket === attempt.current) searchPoint(coords.latitude, coords.longitude);
        },
        (reason) => {
          if (ticket !== attempt.current) return;
          if (!retry && (reason?.code === 2 || reason?.code === 3)) {
            setError("Still locating you. You can use your approximate city or a ZIP code now.");
            if (deadline.current !== null) clearTimeout(deadline.current);
            deadline.current = setTimeout(expired, 12000);
            locate(true);
          } else if (reason?.code === 1) {
            showZip("Location permission is blocked. Allow location in site settings, use your approximate city or enter a ZIP code.");
          } else if (reason?.code === 3) {
            expired();
          } else if (reason?.code === 2) {
            void recover("Your device could not find a location. Use your approximate city or enter a ZIP code.");
          } else {
            showZip("Location could not be accessed. Use your approximate city or a ZIP code.");
          }
        },
        { timeout: retry ? 16000 : 6500, maximumAge: retry ? 0 : 300000, enableHighAccuracy: retry },
      );
    }
    locate(false);
  }
  async function approximate() {
    const ticket = start("network");
    setError("Looking up your approximate city…");
    try {
      const response = await fetch("/api/location/area", { cache: "no-store", signal: AbortSignal.timeout(5500) });
      if (!response.ok) throw Error("unavailable");
      const area = await response.json();
      if (ticket !== attempt.current) return;
      if (!Number.isFinite(area.lat) || !Number.isFinite(area.lon) || !area.city) throw Error("unavailable");
      searchPoint(area.lat, area.lon, [area.city, area.state].filter(Boolean).join(", "));
    } catch {
      if (ticket === attempt.current) showZip("We couldn’t match this network to a US city. Enter a ZIP code to choose your search area.");
    }
  }
  async function findZip(e: React.FormEvent) {
    e.preventDefault();
    const code = zip.trim();
    if (!/^\d{5}$/.test(code)) {
      showZip("Enter a five-digit ZIP code.");
      return;
    }
    const ticket = start("zip");
    setError("Looking up your ZIP area…");
    try {
      const res = await fetch("/geography/2026/" + code.slice(0, 2) + ".json", { signal: AbortSignal.timeout(6500) });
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
        <select disabled={!ready} value={state} onChange={(e) => { cancel(); setBusy(null); go(e.target.value); }}>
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
          disabled={!ready}
          value={radius}
          onChange={(e) => {
            radiusRef.current = e.target.value;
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
                  area: searchParams.get("area") || "",
                  has_photo: searchParams.get("has_photo") || "", search: searchParams.get("search") || "",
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
      <button className="button light" onClick={nearby} disabled={!ready || busy === "device"}>
        <LocateFixed size={16} />
        Near me
      </button>
      <button type="button" className="textBtn" onClick={approximate} disabled={!ready || busy === "network"}>Use my approximate city</button>
      <details className="locationHelp">
        <summary>How nearby search works</summary>
        <p>Near me asks your browser for a location. If you allow it and your device times out, RentSay uses your internet address to estimate a city. You can choose a ZIP code anytime.</p>
        <a href="https://db-ip.com/" target="_blank" rel="noreferrer">IP geolocation by DB-IP</a>
      </details>
      {lat && searchParams.get("area") && <p>Searching near {searchParams.get("area")?.slice(0, 120)} (approximate).</p>}
      {!zipOpen && (
        <button
          type="button"
          className="textBtn"
          disabled={!ready}
          onClick={() => {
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
          <button className="button light" disabled={busy === "zip"}>
            Search near ZIP
          </button>
        </form>
      )}
      {lat && (
        <button
          className="textBtn"
          onClick={() => router.push(discoverUrl({ q, state, group, review, has_photo: searchParams.get("has_photo") || "", search: searchParams.get("search") || "" }))}
        >
          Clear radius search
        </button>
      )}
      {error && <p role="status">{error}</p>}
    </aside>
  );
}
