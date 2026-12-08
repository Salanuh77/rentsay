import { notFound } from "next/navigation";
import { read } from "@/lib/server";
import type { Profile } from "@/lib/models";
import { ReviewForm } from "@/components/ReviewForm";
import { ServiceState } from "@/components/ServiceState";
import { canReview } from "@/lib/format.mjs";
export const metadata = { title: "Write a tenant review" };
export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  if (!/^\d+$/.test(id)) notFound();
  const [profile, categories] = await Promise.all([
    read<Profile>("/landlords/" + id),
    read<{ items: string[] }>("/categories"),
  ]);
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
  return (
    <ReviewForm initial={profile.data} categories={categories.data.items} />
  );
}
