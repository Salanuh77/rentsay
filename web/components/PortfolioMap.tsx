"use client";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Property } from "@/lib/models";
export function PortfolioMap({ properties }: { properties: Property[] }) {
  const node = useRef<HTMLDivElement>(null);
  const [message, setMessage] = useState("");
  const [attempt, setAttempt] = useState(0);
  const rows = useMemo(
    () =>
      properties.filter(
        (p) => Number.isFinite(p.lat) && Number.isFinite(p.lon),
      ),
    [properties],
  );
  useEffect(() => {
    setMessage("");
    if (!rows.length) return;
    let active = true;
    let map: import("maplibre-gl").Map | undefined;
    async function show() {
      const ml = await import("maplibre-gl");
      if (!active || !node.current) return;
      map = new ml.Map({
        container: node.current,
        style:
          process.env.NEXT_PUBLIC_MAP_STYLE ||
          "https://tiles.openfreemap.org/styles/positron",
        center: [rows[0].lon!, rows[0].lat!],
        zoom: 13,
        scrollZoom: false,
        attributionControl: { compact: true },
      });
      map.addControl(
        new ml.NavigationControl({ showCompass: false }),
        "top-right",
      );
      const bounds = new ml.LngLatBounds();
      for (const row of rows) {
        const coords: [number, number] = [row.lon!, row.lat!];
        bounds.extend(coords);
        const popup = new ml.Popup({ offset: 18 }).setText(
          row.address + " · " + row.role,
        );
        new ml.Marker({ color: "#ec8752" })
          .setLngLat(coords)
          .setPopup(popup)
          .addTo(map);
      }
      if (rows.length > 1)
        map.fitBounds(bounds, { padding: 44, maxZoom: 14, duration: 0 });
      map.on("error", () => {
        if (active)
          setMessage(
            "Some map detail is unavailable. The address list below includes every property on this page.",
          );
      });
    }
    show().catch(() => {
      if (active) setMessage("Map unavailable. Explore the addresses below.");
    });
    return () => {
      active = false;
      map?.remove();
    };
  }, [rows, attempt]);
  if (!rows.length)
    return (
      <p className="smallNote" role="status">
        Coordinates unavailable for this page.
      </p>
    );
  return (
    <div>
      <div
        className="portfolioMap"
        role="region"
        aria-label="Documented property locations"
        ref={node}
      />
      {message && (
        <p className="smallNote" role="status">
          {message}{" "}
          <button
            type="button"
            className="textBtn"
            onClick={() => setAttempt((v) => v + 1)}
          >
            Retry map
          </button>
        </p>
      )}
    </div>
  );
}
