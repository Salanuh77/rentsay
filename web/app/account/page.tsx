import { Account } from "@/components/Account";
export const metadata = { title: "Your account" };
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  return <Account next={(await searchParams).next || "/"} />;
}
