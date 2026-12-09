import Link from "next/link";
import { ArrowLeft, ArrowRight, ArrowUpRight } from "lucide-react";
import { ApplicationDetails, applicationTypes, RentalReportDetails } from "@/components/RentalReports";
import { ServiceState } from "@/components/ServiceState";
import { label, safeSource } from "@/lib/format.mjs";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";
import type { RentalAddressReport, RentalOpportunity } from "@/lib/models";
import styles from "./rentals.module.css";

export const metadata = { title: "Rental listings and vacancy reports" };

type Filters = { state?: string; city?: string; kind?: string; offset?: string; cursor?: string; source?: string };
type Opportunities = { items: RentalOpportunity[]; total: number; next_offset: number | null };
const pageSize = 24;
const applicationStates = states.filter(([, code]) => code === "MA" || code === "NY");

function StateField({ state, rural = false }: { state: string; rural?: boolean }) {
  return (
    <label>State
      <select name="state" defaultValue={state}>
        <option value="">{rural ? "All states" : "Both states"}</option>
        {(rural ? states : applicationStates).map(([, code, name]) => <option key={code} value={code}>{name}</option>)}
      </select>
    </label>
  );
}

async function RuralReports({ filters }: { filters: Filters }) {
  const state = states.find(([, code]) => code === filters.state)?.[1] || "";
  const query = new URLSearchParams({ limit: String(pageSize) });
  if (state) query.set("state", state);
  if (filters.cursor && /^[1-9]\d*$/.test(filters.cursor)) query.set("cursor", filters.cursor);
  const { data } = await read<{ items: RentalAddressReport[]; next_cursor?: number }>("/usda-projects?" + query);
  const next = new URLSearchParams({ source: "usda", cursor: String(data?.next_cursor) });
  if (state) next.set("state", state);
  return (
    <>
      <p>USDA reports show vacancies on the date listed. Ask the manager about openings today.</p>
      <form key={state} action="/rentals" className={styles.rural}>
        <input type="hidden" name="source" value="usda" />
        <StateField state={state} rural />
        <button className="button dark">Show reports</button>
      </form>
      {!data ? <ServiceState /> : !data.items.length ? (
        <p role="status">No reported vacancies match this search.</p>
      ) : data.items.map(item => (
        <article key={item.id}>
          <header>
            <h2><Link href={"/properties/" + item.id}>{item.address}</Link></h2>
            <span>{item.city}, {item.state}</span>
          </header>
          <RentalReportDetails reports={item} />
        </article>
      ))}
      {!!data?.next_cursor && <Link className="arrowLink" href={"/rentals?" + next}>More vacancy reports</Link>}
    </>
  );
}

function Opportunity({ item }: { item: RentalOpportunity }) {
  const source = safeSource(item.url);
  const address = item.address || item.city + ", " + item.state;
  return (
    <article>
      <header>
        <h2>
          {item.property_id ? <Link href={"/properties/" + item.property_id}>{address}</Link> :
            source ? <a href={source} target="_blank" rel="noreferrer">{address} <ArrowUpRight aria-hidden size={17} /></a> : address}
        </h2>
        {item.address && <span>{item.city}, {item.state}</span>}
        {item.property_id && item.landlords?.map(owner => (
          <p key={owner.id + "/" + owner.role} className={styles.landlord}>
            {label(owner.role)} · <Link href={"/landlords/" + owner.id}>{owner.name}</Link>
          </p>
        ))}
      </header>
      <ApplicationDetails item={item} />
    </article>
  );
}

async function Applications({ filters }: { filters: Filters }) {
  const state = applicationStates.find(([, code]) => code === filters.state)?.[1] || "";
  const city = typeof filters.city === "string" ? filters.city.trim().slice(0, 100) : "";
  const kind = filters.kind && Object.hasOwn(applicationTypes, filters.kind) ? filters.kind : "";
  const offset = /^\d{1,8}$/.test(filters.offset || "") ? Number(filters.offset) : 0;
  const query = new URLSearchParams();
  if (state) query.set("state", state);
  if (city) query.set("city", city);
  if (kind) query.set("kind", kind);
  const request = new URLSearchParams(query);
  request.set("limit", String(pageSize));
  request.set("offset", String(offset));
  const { data } = await read<Opportunities>("/rentals?" + request);
  function pageUrl(start: number) {
    const page = new URLSearchParams(query);
    if (start) page.set("offset", String(start));
    return page.size ? "/rentals?" + page : "/rentals";
  }
  return (
    <>
      <p>Browse Massachusetts and New York City rentals. Check eligibility and apply with the publisher.</p>
      <form key={query.toString()} action="/rentals" className={styles.filters}>
        <StateField state={state} />
        <label>City or town
          <input name="city" type="search" maxLength={100} defaultValue={city} placeholder="Any city or town" />
        </label>
        <label>Application type
          <select name="kind" defaultValue={kind}>
            <option value="">All types</option>
            {Object.entries(applicationTypes).map(([value, name]) => <option key={value} value={value}>{name}</option>)}
          </select>
        </label>
        <button className="button dark">Show rentals</button>
      </form>
      {!data ? <ServiceState /> : (
        <>
          <div className={styles.results}>
            <p role="status">{resultCount(data, offset)}</p>
            {!!query.size && <Link href="/rentals">Clear filters</Link>}
          </div>
          {data.items.map(item => <Opportunity key={item.id} item={item} />)}
          {!data.items.length && !offset && (
            <p>Try a nearby town or check <Link href="/coverage#state-openings">state housing programs</Link>.</p>
          )}
          {(offset > 0 || data.next_offset != null) && (
            <nav aria-label="Rental pages" className={styles.pages}>
              {offset > 0 && <Link href={pageUrl(Math.max(0, offset - pageSize))}><ArrowLeft size={16} /> Previous</Link>}
              {data.next_offset != null && <Link href={pageUrl(data.next_offset)}>Next listings <ArrowRight size={16} /></Link>}
            </nav>
          )}
        </>
      )}
    </>
  );
}

function resultCount({ items, total }: Opportunities, offset: number) {
  if (!items.length) return offset ? "No more listings on this page." : "No listings match these filters.";
  const count = total.toLocaleString("en-US") + (total === 1 ? " listing" : " listings");
  if (items.length === total) return count;
  return (offset + 1) + "–" + (offset + items.length) + " of " + count;
}

export default async function Page({ searchParams }: { searchParams: Promise<Filters> }) {
  const filters = await searchParams;
  const rural = filters.source === "usda";
  return (
    <div className={"frame contentPage " + styles.directory}>
      <h1>Rental listings</h1>
      <nav className={styles.tabs} aria-label="Rental sources">
        <Link href="/rentals" aria-current={!rural ? "page" : undefined}>Applications</Link>
        <Link href="/rentals?source=usda" aria-current={rural ? "page" : undefined}>Rural housing</Link>
        <Link href="/coverage#state-openings">State programs</Link>
      </nav>
      {rural ? <RuralReports filters={filters} /> : <Applications filters={filters} />}
    </div>
  );
}
