import { RequestForm } from "@/components/RequestForm";
export const metadata = { title: "Directory support" };
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ kind?: string; landlord?: string; review?: string }>;
}) {
  const p = await searchParams;
  return (
    <RequestForm
      kind={p.kind || "profile"}
      landlord={Number(p.landlord) || undefined}
      review={Number(p.review) || undefined}
    />
  );
}
