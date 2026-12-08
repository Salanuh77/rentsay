import Link from "next/link";
import { read } from "@/lib/server";
import { states } from "@/lib/states.mjs";

export async function PropertySearchCoverage({ state }: { state: string }) {
  const name = states.find(([, code]) => code === state)?.[2];
  if (!name)
    return (
      <p className="smallNote">
        Rental records depend on the city, county or state publishing them.{" "}
        <Link href="/coverage">Compare coverage by state</Link>
      </p>
    );
  const { data } = await read<{
    directory_sources: { title: string; indexed_rows: number }[];
  }>("/coverage/" + state);
  const sources = data?.directory_sources;
  const indexed = sources?.filter((source) => source.indexed_rows > 0);
  return (
    <aside className="coverageExcerpt" aria-label="State coverage">
      <h3>Coverage in {name}</h3>
      <p>
        {indexed?.length
          ? "Indexed sources include " +
            indexed
              .slice(0, 2)
              .map((s) => s.title)
              .join(" and ") +
            ". "
          : sources?.length
            ? "The listed publishers have contributed no searchable addresses here. "
            : sources
              ? "No directory sources are currently listed for this state. "
              : ""}
        Rental records vary by city, county and program.
      </p>
      <Link className="arrowLink" href={"/coverage/" + state}>
        View {name} sources and coverage
      </Link>
    </aside>
  );
}
