import { notFound } from "next/navigation";
import { read } from "@/lib/server";
import type { Profile, PropertyProfile } from "@/lib/models";
import { ReviewForm } from "@/components/ReviewForm";
import { ServiceState } from "@/components/ServiceState";
import { canRateRelationship, canReview } from "@/lib/format.mjs";
export const metadata = { title: "Write a tenant review" };
export default async function Page({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ property?: string }>;
}) {
  const { id } = await params;
  if (!/^\d+$/.test(id)) notFound();
  const query = await searchParams;
  const selected = query.property;
  const [profile, categories, facilityCategories, property] = await Promise.all(
    [
      read<Profile>("/landlords/" + id),
      read<{ items: string[] }>("/categories"),
      read<{ items: string[] }>("/property-categories"),
      selected && /^[1-9]\d*$/.test(selected)
        ? read<PropertyProfile>(
            "/properties/" + selected + "?landlord_id=" + id,
          )
        : null,
    ],
  );
  if (profile.status === 404) notFound();
  if (!profile.data || !categories.data)
    return (
      <div className="frame contentPage">
        <ServiceState pageHeading />
      </div>
    );
  if (!canReview(profile.data))
    return (
      <div className="frame contentPage">
        <ServiceState
          pageHeading
          title="Rental relationship unconfirmed"
          message="Tenant reviews require a documented landlord or management relationship."
          href={"/requests?kind=correction&landlord=" + id}
          label="Submit relationship evidence"
        />
      </div>
    );
  if (
    selected &&
    !property?.data?.relationships?.some(
      (r) => r.landlord_id === profile.data!.id && canRateRelationship(r),
    )
  )
    return (
      <div className="frame contentPage">
        <ServiceState
          pageHeading
          title="Property relationship unavailable"
          message="This rental could not be confirmed for the selected landlord."
          href={"/landlords/" + id + "/review"}
          label="Choose another rental"
        />
      </div>
    );
  return (
    <ReviewForm
      initial={profile.data}
      categories={categories.data.items}
      propertyCategories={facilityCategories.data?.items || []}
      initialProperty={property?.data ?? null}
    />
  );
}
