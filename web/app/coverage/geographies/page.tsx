import Link from "next/link";
import { read } from "@/lib/server";
import { ServiceState } from "@/components/ServiceState";

export const metadata = { title: "Census geography coverage" };

const names: Record<string, string> = {
  state: "State or territory",
  county: "County or equivalent",
  place: "City, town or Census-designated place",
  cousub: "County subdivision",
  tract: "Census tract",
  bg: "Block group",
  tabblock20: "Census block",
  region: "Census region",
  division: "Census division",
  cbsa: "Metropolitan or micropolitan area",
  cd119: "119th congressional district",
  csa: "Combined statistical area",
  metdiv: "Metropolitan division",
  aiannh: "Tribal or Native Hawaiian area",
  elsd: "Elementary school district",
  scsd: "Secondary school district",
  unsd: "Unified school district",
  sldl: "State legislative district (lower)",
  sldu: "State legislative district (upper)",
  zcta520: "ZIP Code Tabulation Area",
  puma20: "Public Use Microdata Area",
  uac20: "Urban area",
  ua20: "Urban area",
  vtd: "Voting district",
};
type Source = {
  dataset: string;
  vintage: number;
  layer: string;
  product: string;
  scope: string;
  records: number;
  source_url: string;
};
type Area = {
  dataset: string;
  geoid: string;
  geoidfq: string | null;
  name: string;
  state_code: string | null;
  layer: string;
  product: string;
  vintage: number;
  source_url: string;
};
type Matches = {
  items: Area[];
  next_cursor?: string | null;
  address?: string;
  has_point?: boolean;
};

export default async function Geographies({
  searchParams,
}: {
  searchParams: Promise<{
    q?: string;
    layer?: string;
    after?: string;
    property_id?: string;
  }>;
}) {
  const params = await searchParams;
  const property = params.property_id || "";
  const q = typeof params.q === "string" ? params.q : "";
  const layer =
    typeof params.layer === "string" ? params.layer : q ? "" : "state";
  const filter = new URLSearchParams({ q, layer, limit: "40" });
  if (params.after) filter.set("after", params.after);
  const [sources, matches] = await Promise.all([
    read<{ items: Source[] }>("/geographies/layers"),
    /^\d+$/.test(property)
      ? read<Matches>("/properties/" + property + "/geographies")
      : read<Matches>("/geographies?" + filter),
  ]);
  const layers = [
    ...new Set((sources.data?.items || []).map((s) => s.layer)),
  ].sort();
  const next = new URLSearchParams({
    q,
    layer,
    after: matches.data?.next_cursor || "",
  });
  return (
    <div className="frame contentPage">
      <Link href="/coverage">← Data coverage</Link>
      <h1>Census geography</h1>
      <p className="lead">
        Find official boundaries by name or Census geographic identifier
        (GEOID).
      </p>
      <form method="get" action="/coverage/geographies">
        <label>
          Geography name or GEOID{" "}
          <input name="q" defaultValue={q} maxLength={100} />
        </label>{" "}
        <label>
          Area type{" "}
          <select name="layer" defaultValue={layer}>
            <option value="">All imported types</option>
            {layers.map((key) => (
              <option key={key} value={key}>
                {names[key] || key}
              </option>
            ))}
          </select>
        </label>{" "}
        <button className="button" type="submit">
          Find areas
        </button>
      </form>
      <section className="profileSection">
        <h2>
          {matches.data?.address
            ? "Areas containing " + matches.data.address
            : "Matching areas"}
        </h2>
        {matches.data?.address && (
          <Link href={"/properties/" + property}>Return to rental record</Link>
        )}
        {matches.status === 404 ? (
          <p>Rental record unavailable.</p>
        ) : !matches.data ? (
          <ServiceState />
        ) : !matches.data.items.length ? (
          <p>
            {matches.data.has_point === false
              ? "This rental has no point coordinates to match against the boundaries."
              : "No matching areas in the imported layers."}
          </p>
        ) : (
          <div className="tableScroll">
            <table>
              <thead>
                <tr>
                  <th>Area</th>
                  <th>GEOID</th>
                  <th>Boundary type</th>
                  <th>Publisher file</th>
                </tr>
              </thead>
              <tbody>
                {matches.data.items.map((a) => (
                  <tr key={a.dataset + ":" + a.geoid}>
                    <th scope="row">
                      {a.name}
                      {a.state_code && a.layer !== "state"
                        ? ", " + a.state_code
                        : ""}
                    </th>
                    <td>{a.geoid}</td>
                    <td>
                      {names[a.layer] || a.layer} · {a.vintage}
                      <br />
                      {a.product === "cartographic"
                        ? "Generalized 1:500,000"
                        : "TIGER/Line"}
                    </td>
                    <td>
                      <a href={a.source_url}>Census ZIP</a>
                      {" · "}
                      <a
                        href={
                          "/api/geographies/shape?" +
                          new URLSearchParams({
                            dataset: a.dataset,
                            geoid: a.geoid,
                          })
                        }
                      >
                        GeoJSON
                      </a>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {matches.data?.next_cursor && (
          <Link className="button light" href={"/coverage/geographies?" + next}>
            Next areas
          </Link>
        )}
      </section>
      <section className="profileSection">
        <h2>Imported boundary layers</h2>
        <p>
          A rental point can fall inside overlapping districts. Simplified
          cartographic boundaries may omit coastal points or shift an edge. Each
          match uses the published boundary vintage.
        </p>
        {!sources.data ? (
          <ServiceState />
        ) : !sources.data.items.length ? (
          <p>Awaiting the first Census boundary import.</p>
        ) : (
          <ul>
            {sources.data.items.map((s) => (
              <li key={s.dataset}>
                <a href={s.source_url}>
                  {s.vintage} {names[s.layer] || s.layer}
                </a>
                {" · "}
                {s.scope === "us" ? "National" : "State FIPS " + s.scope} ·{" "}
                {s.records.toLocaleString("en-US")} areas
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
