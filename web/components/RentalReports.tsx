import { dateText, safeSource } from "@/lib/format.mjs";
import type { RentalReports, MetrolistOpportunity } from "@/lib/models";
import styles from "./RentalReports.module.css";

export const applicationTypes = {
  first: "First come, first served",
  lottery: "Rental lottery",
  waitlist: "Waitlist",
};

function unitDescription(unit: MetrolistOpportunity["units"][number]) {
  const { bedrooms, monthly_usd_cents: cents, ami_percent: ami } = unit;
  const rent = cents != null && cents > 0
    ? (cents / 100).toLocaleString("en-US", {
        style: "currency", currency: "USD", minimumFractionDigits: cents % 100 ? 2 : 0,
      }) + " / month"
    : null;
  return [
    bedrooms === 0 ? "Studio" : bedrooms != null && bedrooms + " bed",
    rent,
    ami != null && ami + "% of area median income",
  ].filter(Boolean).join(" · ");
}

export function ApplicationDetails({ item }: { item: MetrolistOpportunity }) {
  const url = safeSource(item.url);
  const descriptions = [...new Set((item.units ?? []).map(unitDescription).filter(Boolean))];
  const source = item.source_title || "Boston Metrolist";
  return (
    <div className={styles.report}>
      <strong>{applicationTypes[item.kind]}</strong>
      {item.deadline && <span> · Apply by {dateText(item.deadline)}</span>}
      {item.income_restricted != null && (
        <p className={styles.income}>{item.income_restricted ? "Income limits apply" : "No income restrictions"}</p>
      )}
      {descriptions.length > 0 && (
        <ul>{descriptions.slice(0, 3).map((text) => <li key={text}>{text}</li>)}</ul>
      )}
      {descriptions.length > 3 && (
        <details>
          <summary>{descriptions.length - 3} more rental options</summary>
          <ul>{descriptions.slice(3).map((text) => <li key={text}>{text}</li>)}</ul>
        </details>
      )}
      {!item.units?.some(unit => (unit.monthly_usd_cents ?? 0) > 0) && (
        <p className={styles.income}>Check the listing for rent details.</p>
      )}
      <small>
        {url && <a href={url} target="_blank" rel="noreferrer">View on {source}</a>}
        {item.checked_at && <> · Checked {dateText(item.checked_at)}</>}
      </small>
    </div>
  );
}

export function RentalReportDetails({ reports }: { reports: RentalReports }) {
  return <>
    {reports.metrolist_opportunities?.map(item => <ApplicationDetails key={item.id} item={item} />)}
    {reports.ny_opportunities?.map(item => <ApplicationDetails key={item.id} item={item} />)}
    {reports.usda_projects?.map((project) => {
      const url = safeSource(project.source_url);
      const count = project.vacant_units;
      return <div className={styles.report} key={project.project_id}>
        <strong>{project.project_name}</strong>
        <p>{count == null ? "Vacancy count unavailable" : count + " of " + project.total_units + " units reported vacant"} on {dateText(project.report_date)}</p>
        {!!project.unit_mix?.length && <p>Building mix · {project.unit_mix.map(
          (group) => group.units + " × " + group.bedrooms + " bed"
        ).join(" · ")}</p>}
        {url && <small><a href={url} target="_blank" rel="noreferrer">USDA project report</a></small>}
      </div>;
    })}
  </>;
}
