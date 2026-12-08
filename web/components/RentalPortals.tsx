import { ArrowUpRight } from "lucide-react";
import portals from "@/lib/rental-portals.json";
import styles from "@/app/coverage/[state]/sources.module.css";

export function RentalPortals({ state }: { state: string }) {
  const local = portals.filter((portal) => portal.state === state);
  if (!local.length) return null;
  return (
    <section id="rental-openings" className="profileSection" aria-labelledby="openings-title">
      <h2 id="openings-title">Rental openings and waitlists</h2>
      <p className={styles.intro}>Check the housing program’s site for current openings, eligibility, deadlines and how to apply.</p>
      <ul className={styles.candidates}>
        {local.map((portal) => <li key={portal.url}>
          <div>
            <h3><a className={styles.sourceLink} href={portal.url} rel="noreferrer">{portal.name}<ArrowUpRight aria-hidden="true" size={14} /></a></h3>
            <small>{portal.area}</small>
          </div>
          <p>{portal.description}</p>
        </li>)}
      </ul>
    </section>
  );
}
