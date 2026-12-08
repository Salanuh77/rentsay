import { VerifyEmail } from "@/components/VerifyEmail";

export const metadata = {
  title: "Verify your email",
  referrer: "no-referrer",
  robots: { index: false, follow: false },
};
export default function Page() {
  return <VerifyEmail />;
}
