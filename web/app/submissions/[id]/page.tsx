import Link from "next/link";
import { notFound } from "next/navigation";
import { read } from "@/lib/server";
import { dateText, label, safeSource } from "@/lib/format.mjs";
import { ServiceState } from "@/components/ServiceState";
export const metadata = { title: "Community record provenance" };
export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  if (!/^[1-9]\d*$/.test(id)) notFound();
  const { data, status } = await read<{
    id: number;
    landlord_id?: number;
    property_id?: number;
    role?: string;
    approved_at: string;
    source_url?: string;
  }>("/submissions/" + id);
  if (status === 404) notFound();
  if (!data)
    return (
      <div className="narrow contentPage">
        <ServiceState pageHeading />
      </div>
    );
  return (
    <div className="narrow contentPage">
      <span className="eyebrow">
        <i className="stroke" />
        Source provenance
      </span>
      <h1>Community contribution</h1>
      <div className="formPanel">
        <p>
          RentSay approved submission #{id} on {dateText(data.approved_at)}.
          This information was supplied by a community member.
        </p>
        {data.role && <p>Reported role · {label(data.role)}</p>}
        {data.landlord_id && (
          <Link className="arrowLink" href={"/landlords/" + data.landlord_id}>
            View landlord record
          </Link>
        )}
        {data.property_id && (
          <Link className="arrowLink" href={"/properties/" + data.property_id}>
            View rental property
          </Link>
        )}
        {data.source_url &&
          safeSource(data.source_url)?.startsWith("https://") && (
            <a
              className="arrowLink"
              href={safeSource(data.source_url)!}
              target="_blank"
              rel="noreferrer"
            >
              Open supporting source
            </a>
          )}
      </div>
    </div>
  );
}
