import Link from "next/link";
import { RentalReportDetails } from "@/components/RentalReports";
import { ServiceState } from "@/components/ServiceState";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";
import type { RentalReports, PropertyAddress } from "@/lib/models";
import styles from "./rentals.module.css";

export const metadata = { title: "Rental listings and vacancy reports" };

type RentalPage = {
  items: (Pick<PropertyAddress, "id" | "address" | "city" | "state"> & RentalReports)[];
  next_cursor?: number | null;
};

export default async function Page({ searchParams }: {
  searchParams: Promise<{ source?: string; state?: string; cursor?: string }>;
}) {
  const params = await searchParams;
  const rural = params.source === "usda";
  const state = states.find(([, code]) => code === params.state)?.[1] || "";
  const query = new URLSearchParams({ limit: "24" });
  if (state) query.set("state", state);
  if (params.cursor && /^[1-9]\d*$/.test(params.cursor)) query.set("cursor", params.cursor);
  const { data } = await read<RentalPage>(rural ? "/usda-projects?" + query : "/metrolist");
  const next = new URLSearchParams({ source: "usda", cursor: String(data?.next_cursor) });
  if (state) next.set("state", state);

  return (
    <div className={"frame contentPage " + styles.directory}>
      <h1>Rental listings and vacancy reports</h1>
      <nav aria-label="Rental sources">
        <Link href="/rentals" aria-current={!rural ? "page" : undefined}>Greater Boston</Link>
        <Link href="/rentals?source=usda" aria-current={rural ? "page" : undefined}>Rural housing</Link>
        <Link href="/coverage#state-openings">State programs</Link>
      </nav>
      {rural ? <>
        <p>USDA records show which buildings reported vacancies on the date shown. Ask the manager about openings today.</p>
        <form action="/rentals">
          <input type="hidden" name="source" value="usda" />
          <label>State
            <select name="state" defaultValue={state}>
              <option value="">All states</option>
              {states.map(([, code, name]) => <option key={code} value={code}>{name}</option>)}
            </select>
          </label>
          <button className="button dark">Show reports</button>
        </form>
      </> : (
        <p>Income-restricted rentals from Boston Metrolist. Check the original listing for eligibility, application instructions and availability.</p>
      )}
      {!data ? <ServiceState /> : !data.items.length ? (
        <p role="status">{rural ? "No reported vacancies match this search." : "No current Metrolist applications match a RentSay address."}</p>
      ) : data.items.map((item) => (
        <article key={item.id}>
          <header>
            <h2><Link href={"/properties/" + item.id}>{item.address}</Link></h2>
            <span>{item.city}, {item.state}</span>
          </header>
          <div><RentalReportDetails reports={item} /></div>
        </article>
      ))}
      {rural && !!data?.next_cursor && (
        <Link className="arrowLink" href={"/rentals?" + next}>More vacancy reports</Link>
      )}
    </div>
  );
}
