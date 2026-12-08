import {
  ContributionForm,
  type ContributionMode,
} from "@/components/ContributionForm";
import { read } from "@/lib/server";
import { resolveMode, propertySearchContext } from "@/lib/submissions.mjs";
import type { Profile, PropertyProfile } from "@/lib/models";
export const metadata = { title: "Add a landlord or property" };
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{
    mode?: string;
    landlord?: string;
    property?: string;
    from?: string;
    q?: string;
    state?: string;
    has_photo?: string;
  }>;
}) {
  const params = await searchParams;
  const valid = (value: unknown) =>
    typeof value === "string" && /^[1-9]\d*$/.test(value);
  const [landlord, property] = await Promise.all([
    valid(params.landlord)
      ? read<Profile>("/landlords/" + params.landlord)
      : null,
    valid(params.property)
      ? read<PropertyProfile>("/properties/" + params.property)
      : null,
  ]);
  const l = landlord?.data,
    p = property?.data;
  return (
    <ContributionForm
      searchContext={propertySearchContext(params)}
      initialMode={resolveMode(params.mode, l?.id, p?.id) as ContributionMode}
      initialLandlord={l ? { id: l.id, title: l.name, subtitle: l.kind } : null}
      initialProperty={
        p
          ? {
              id: p.id,
              title: p.address,
              subtitle: [p.city, p.state, p.zip].join(", "),
            }
          : null
      }
    />
  );
}
