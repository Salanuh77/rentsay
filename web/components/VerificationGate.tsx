import Link from "next/link";

export function VerificationGate({ next }: { next: string }) {
  return (
    <section className="formPanel">
      <h2>Verify your email to continue</h2>
      <p>
        Confirm your private email address before sending this contribution.
      </p>
      <Link
        className="button dark"
        href={"/account?next=" + encodeURIComponent(next)}
      >
        Manage email verification
      </Link>
    </section>
  );
}
