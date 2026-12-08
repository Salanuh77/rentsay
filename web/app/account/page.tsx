import { Account } from "@/components/Account";
import { read } from "@/lib/server";
export const metadata = { title: "Your account" };
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ next?: string; auth_error?: string }>;
}) {
  const [query, options] = await Promise.all([
    searchParams,
    read<{ google: boolean; email_verification: boolean }>("/auth/options"),
  ]);
  return (
    <Account
      next={query.next || "/"}
      options={options.data}
      googleError={
        query.auth_error === "reauth"
          ? "reauth"
          : query.auth_error === "google"
            ? "google"
            : null
      }
    />
  );
}
