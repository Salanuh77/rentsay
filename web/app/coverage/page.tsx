import Link from "next/link";
import { ArrowUpRight, Database } from "lucide-react";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";
import { dateText } from "@/lib/format.mjs";
import type { Coverage } from "@/lib/models";
import { ServiceState } from "@/components/ServiceState";
import portals from "@/lib/rental-portals.json";
export const metadata = { title: "United States coverage" };
export default async function Page() {
  const { data } = await read<{ items: Coverage[] }>("/coverage");
  return (
    <div className="frame contentPage">
      <span className="eyebrow">
        <i className="stroke" />
        National atlas
      </span>
      <h1>Data coverage</h1>
      <Link className="arrowLink" href="/atlas">Open the national atlas <ArrowUpRight size={15}/></Link>
      <Link className="arrowLink" href="/coverage/geographies">Browse Census boundary coverage <ArrowUpRight size={15}/></Link>
      <p className="lead">
        Explore the public rental data available in each state. Source records
        can overlap, and coverage varies by program and locality.
      </p>
      <div className="dataNotice">
        <Database size={20} />
        <p>
          Source rows are counts reported by publishers. Indexed rows are
          records processed by RentSay. Each profile links to the source
          behind its property relationships.
        </p>
      </div>
      <section className="profileSection" aria-labelledby="state-openings">
        <h2 id="state-openings">Rental openings and waitlists</h2>
        <p>Find housing programs by state and see which cities they serve.</p>
        <ul className="portalStateLinks">
          {states.filter(([, code]) => portals.some((portal) => portal.state === code)).map(([, code, name]) =>
            <li key={code}><Link className="arrowLink" href={"/coverage/" + code + "#rental-openings"} aria-label={name + " rental openings and waitlists"}>{name}<ArrowUpRight size={14} aria-hidden="true" /></Link></li>
          )}
        </ul>
      </section>
      {!data && (
        <ServiceState message="State links remain available while coverage counts are offline." />
      )}
      <div className="tableScroll">
        <table>
          <caption className="srOnly">Coverage for all 50 states</caption>
          <thead>
            <tr>
              <th>State</th>
              <th>Registered feeds</th>
              <th>Source rows</th>
              <th>Indexed rows</th>
              <th>Last import</th>
            </tr>
          </thead>
          <tbody>
            {states.map(([, code, name]) => {
              const r = data?.items.find((i) => i.state === code);
              return (
                <tr key={code}>
                  <th scope="row">
                    <Link href={"/discover?state=" + code}>
                      {name}
                      <ArrowUpRight size={13} />
                    </Link>
                  </th>
                  <td>
                    <Link className="textBtn" href={"/coverage/" + code} aria-label={name + " data sources"}>
                      {r ? r.datasets + (r.datasets === 1 ? " feed" : " feeds") : "View sources"}
                    </Link>
                  </td>
                  <td>{r?.upstream_records.toLocaleString("en-US") ?? "—"}</td>
                  <td>{r?.indexed_records.toLocaleString("en-US") ?? "—"}</td>
                  <td>
                    {r?.refreshed ? dateText(r.refreshed) : "Awaiting import"}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
