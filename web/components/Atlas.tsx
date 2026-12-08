import { geoAlbersUsa, geoPath } from "d3-geo";
import { feature } from "topojson-client";
import type { Topology, GeometryCollection } from "topojson-specification";
import atlas from "us-atlas/states-albers-10m.json";
import { Crosshair, MoveUpRight, Compass } from "lucide-react";
import Link from "next/link";
import { states } from "@/lib/states.mjs";
const topo = atlas as unknown as Topology<{ states: GeometryCollection }>;
const shapes = feature(topo, topo.objects.states).features;
const path = geoPath();
const projection = geoAlbersUsa().scale(1300).translate([487.5, 305]);
const cities = [
  { name: "Los Angeles", coordinates: [-118.244, 34.052] },
  { name: "Austin", coordinates: [-97.743, 30.267] },
  { name: "Chicago", coordinates: [-87.63, 41.878] },
  { name: "New York", coordinates: [-74.006, 40.713] },
];
export function Atlas() {
  return (
    <section className="atlasPanel" aria-label="United States coverage atlas">
      <div className="plateTop">
        <span>
          <i className="orangeDot" />
          National atlas
        </span>
        <span className="plateCoordinates">Select a state</span>
      </div>
      <svg
        viewBox="0 0 975 615"
        aria-label="Browse rental records by state"
        className="usMap"
        preserveAspectRatio="xMidYMid meet"
      >
        <defs>
          <pattern
            id="hatch"
            width="6"
            height="6"
            patternUnits="userSpaceOnUse"
            patternTransform="rotate(32)"
          >
            <line
              x1="0"
              x2="0"
              y2="6"
              stroke="#fff"
              strokeOpacity=".14"
              strokeWidth="1.4"
            />
          </pattern>
        </defs>
        {shapes.map((s) => {
          const i = Number(s.id);
          const state = states.find(([fips]) => fips === String(s.id));
          if (!state) return null;
          return (
            <a
              key={s.id}
              href={"/discover?state=" + state[1]}
              tabIndex={-1}
              aria-label={"Browse " + state[2]}
            >
              <title>{state[2]}</title>
              <path
                d={path(s) || ""}
                fill={
                  ["#686daf", "#7379bb", "#8086c5", "#9195cf", "#757bb7"][i % 5]
                }
                stroke="#252b53"
                strokeWidth="1.65"
              />
              <path d={path(s) || ""} fill="url(#hatch)" />
            </a>
          );
        })}
        {cities.map((city) => (
          <g
            key={city.name}
            pointerEvents="none"
            transform={`translate(${projection(city.coordinates as [number, number])?.join(" ")})`}
          >
            <circle r="18" fill="#ffaf75" fillOpacity=".23" />
            <circle r="7.5" fill="#ffa865" stroke="#292e51" strokeWidth="3" />
          </g>
        ))}
      </svg>
      <Compass className="compass" size={31} strokeWidth={1} />
      <div className="plateBottom">
        <span>
          <Crosshair size={15} /> United States
        </span>
        <Link href="/coverage" aria-label="Open coverage atlas">
          <MoveUpRight size={17} />
        </Link>
      </div>
    </section>
  );
}
export function StateShape({ code }: { code: string }) {
  const fips = states.find((s) => s[1] === code)?.[0];
  const shape = shapes.find((s) => String(s.id) === fips);
  if (!shape) return null;
  const [[x, y], [ex, ey]] = path.bounds(shape);
  const w = ex - x,
    h = ey - y;
  return (
    <svg
      viewBox={`${x - w * 0.08} ${y - h * 0.08} ${w * 1.16} ${h * 1.16}`}
      aria-hidden="true"
      className="stateShape"
    >
      <path
        d={path(shape) || ""}
        fill="currentColor"
        stroke="currentColor"
        strokeWidth="1.5"
      />
    </svg>
  );
}
