import Link from "next/link";
import {
  ArrowUpRight,
  ArrowRight,
  Globe2,
  Layers3,
  Building2,
  MapPin,
} from "lucide-react";
import { Atlas, StateShape } from "@/components/Atlas";
import { SearchBox } from "@/components/SearchBox";
import { read } from "@/lib/server";
import type { Coverage, Stats } from "@/lib/models";
import { stateName } from "@/lib/states.mjs";
export const dynamic = "force-dynamic";
export const metadata = { title: "United States rental atlas" };
const regions = [
  ["CA", "Pacific coast"],
  ["NY", "Northeast"],
  ["TX", "South central"],
  ["IL", "Midwest"],
];
export default async function Home() {
  const [stats, coverage] = await Promise.all([
    read<Stats>("/stats"),
    read<{ items: Coverage[] }>("/coverage"),
  ]);
  return (
    <>
      <div className="frame">
        <section className="hero">
          <div className="heroCopy">
            <span className="eyebrow">
              <i className="stroke" />
              Rental transparency directory
            </span>
            <h1>
              Know who you’re
              <br />
              <em>renting from.</em>
            </h1>
            <p>
              Look up a landlord, explore their properties, and read what it’s
              like to rent from them.
            </p>
            <SearchBox />
            <div className="try">
              <span>Try</span>
              {["New York", "Chicago", "Los Angeles"].map((city) => (
                <Link
                  key={city}
                  href={"/discover?q=" + encodeURIComponent(city)}
                >
                  {city}
                  <ArrowUpRight size={12} />
                </Link>
              ))}
            </div>
          </div>
          <Atlas />
        </section>
        <section className="statBar" aria-label="Directory at a glance">
          <div>
            <Globe2 />
            <span>
              <strong>50</strong> states in the atlas
            </span>
          </div>
          <div>
            <Building2 />
            <span>
              <strong>
                {stats.data?.landlords.toLocaleString("en-US") ?? "—"}
              </strong>{" "}
              indexed profiles
            </span>
          </div>
          <div>
            <Layers3 />
            <span>
              <strong>
                {stats.data?.properties.toLocaleString("en-US") ?? "—"}
              </strong>{" "}
              property records
            </span>
          </div>
        </section>
        <section className="regions">
          <div className="sectionHead">
            <div>
              <span className="eyebrow">
                <i className="stroke" />
                Location index
              </span>
              <h2>Explore by state</h2>
            </div>
            <Link className="arrowLink" href="/coverage">
              View all states <ArrowRight size={16} />
            </Link>
          </div>
          <div className="regionGrid">
            {regions.map(([code, region], i) => {
              const data = coverage.data?.items.find((c) => c.state === code);
              return (
                <Link
                  className={"regionCard tint" + i}
                  key={code}
                  href={"/discover?state=" + code}
                >
                  <div className="regionArt">
                    <span className="stamp">{code}</span>
                    <StateShape code={code} />
                  </div>
                  <div className="regionText">
                    <small>
                      <MapPin size={12} />
                      {region}
                    </small>
                    <div>
                      <h3>{stateName(code)}</h3>
                      <ArrowUpRight size={18} />
                    </div>
                    {data && (
                      <p>
                        {data.indexed_records.toLocaleString("en-US")} indexed
                        source records
                      </p>
                    )}
                  </div>
                </Link>
              );
            })}
          </div>
          <div className="contributeStrip">
            <div>
              <h3>Missing a rental record?</h3>
              <p>
                Suggest a landlord, rental address or property relationship.
              </p>
            </div>
            <Link className="button light" href="/contribute">
              Add a landlord or property <ArrowRight size={16} />
            </Link>
          </div>
        </section>
      </div>
    </>
  );
}
