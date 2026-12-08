import { ArrowUpRight } from "lucide-react";
import { read } from "@/lib/server";
type Sponsor = {
  id: number;
  business_name: string;
  city: string;
  state: string;
  website: string;
  click_url: string;
};
export async function SponsoredPlacement({
  state,
  city,
}: {
  state: string;
  city: string;
}) {
  const { data } = await read<{ items: Sponsor[] }>(
    "/sponsorships?" +
      new URLSearchParams({ state, ...(city ? { city } : {}) }),
  );
  const chosen = data?.items?.find(
    (item) =>
      Number.isSafeInteger(item.id) &&
      item.id > 0 &&
      item.business_name?.trim() &&
      item.state === state &&
      (!item.city || item.city.toLowerCase() === city.toLowerCase()) &&
      item.click_url === "/api/sponsorships/" + item.id + "/visit",
  );
  if (!chosen) return null;
  return (
    <aside className="sponsorCard" aria-label="Sponsored placement">
      <span className="sponsorLabel">Sponsored</span>
      <a
        href={chosen.click_url}
        rel="sponsored noopener noreferrer"
        target="_blank"
      >
        {chosen.business_name} <ArrowUpRight size={15} />
      </a>
      <p>{[chosen.city, chosen.state].filter(Boolean).join(", ")}</p>
    </aside>
  );
}
