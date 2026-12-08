import Link from "next/link";
export function Brand() {
  return (
    <Link href="/" className="brand" aria-label="RentSay home">
      <img src="/brand/rentsay-mark.svg" width="36" height="36" alt="" />
      <span>RentSay</span>
    </Link>
  );
}
