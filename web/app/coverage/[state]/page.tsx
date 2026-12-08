import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, ArrowUpRight } from "lucide-react";
import { ServiceState } from "@/components/ServiceState";
import { RentalPortals } from "@/components/RentalPortals";
import { dateText, label, safeSource } from "@/lib/format.mjs";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";
import styles from "./sources.module.css";

type Route = { params: Promise<{ state: string }> };
type DirectorySource = {
  title: string;
  upstream_rows: number;
  indexed_rows: number;
  last_import: string | null;
  publisher_url: string;
};
type Candidate = {
  title: string;
  locality: string;
  purpose: string;
  clearance: string;
  publisher_url: string;
  terms_url?: string;
  checked: string;
};
type Coverage = { directory_sources: DirectorySource[]; research_sources: Candidate[] };

function findState(code: string) {
  return states.find(([, abbreviation]) => abbreviation === code.toUpperCase());
}
export async function generateMetadata({ params }: Route) {
  const state = findState((await params).state);
  return { title: state ? state[2] + " data sources" : "Data coverage" };
}

function SourceLink({ url, title }: { url?: string; title: string }) {
  const href = url && safeSource(url);
  return href ? <a className={styles.sourceLink} href={href}>{title}<ArrowUpRight size={13} aria-hidden="true" /></a> : <>{title}</>;
}
export default async function Page({ params }: Route) {
  const state = findState((await params).state);
  if (!state) notFound();
  const [, code, name] = state;
  const { data } = await read<Coverage>("/coverage/" + code);
  return (
    <div className="frame contentPage">
      <Link className="back" href="/coverage"><ArrowLeft size={16} /> All states</Link>
      <h1>{name} data sources</h1>
      <p className="lead">See which public records feed the directory and which parcel and address sources are under review.</p>
      <Link className="arrowLink" href={"/discover?state=" + code + "&search=landlord"}>Find landlords in {name}<ArrowUpRight size={15} /></Link>
      <RentalPortals state={code} />
      {!data ? <ServiceState title="Source details are temporarily unavailable" /> : <>
        <section className="profileSection">
          <h2>Directory sources</h2>
          <p className={styles.intro}>Source rows are reported by the publisher. Indexed rows count records processed by RentSay.</p>
          {data.directory_sources.length ? <div className="tableScroll"><table className={styles.sources}>
            <caption className="srOnly">Directory feeds for {name}</caption>
            <thead><tr><th>Source</th><th>Source rows</th><th>Indexed rows</th><th>Last import</th></tr></thead>
            <tbody>{data.directory_sources.map((s) => <tr key={s.publisher_url + s.title}>
              <th scope="row"><SourceLink url={s.publisher_url} title={s.title} /></th>
              <td>{s.upstream_rows.toLocaleString("en-US")}</td><td>{s.indexed_rows.toLocaleString("en-US")}</td>
              <td>{s.last_import ? dateText(s.last_import) : "Awaiting import"}</td>
            </tr>)}</tbody>
          </table></div> : <p>No directory feeds are active in {name} yet.</p>}
        </section>
        <section className="profileSection">
          <h2>Sources under review</h2>
          <p className={styles.intro}>These {data.research_sources.length.toLocaleString("en-US")} datasets are candidates for matching parcels or locating addresses. Import requires a review of the publisher’s reuse terms.</p>
          <ul className={styles.candidates}>{data.research_sources.map((s) => <li key={s.locality + s.publisher_url}>
            <div><h3>{s.locality}</h3><SourceLink url={s.publisher_url} title={s.title.replaceAll("_", " ")} /></div>
            <div><p>{label(s.purpose)}</p><p>{label(s.clearance)}{s.terms_url && <> · <SourceLink url={s.terms_url} title="Publisher terms" /></>}</p>
              <small>Source checked {dateText(s.checked)}</small></div>
          </li>)}</ul>
        </section>
      </>}
    </div>
  );
}
