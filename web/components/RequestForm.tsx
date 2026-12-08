"use client";
import Link from "next/link";
import { useState } from "react";
import { api } from "@/lib/client";
import { useSession } from "./Session";
import { VerificationGate } from "./VerificationGate";
const kinds: Record<string, string> = {
  profile: "Request a profile",
  correction: "Request a correction",
  report: "Report a review",
  dispute: "Dispute a review",
};
export function RequestForm({
  kind,
  landlord,
  review,
}: {
  kind: string;
  landlord?: number;
  review?: number;
}) {
  const session = useSession();
  const [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [done, setDone] = useState(false);
  const mode = kinds[kind] ? kind : "profile";
  const title = kinds[mode];
  const back =
    "/requests?" +
    new URLSearchParams({
      kind: mode,
      ...(landlord ? { landlord: String(landlord) } : {}),
      ...(review ? { review: String(review) } : {}),
    });
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const details = new FormData(e.currentTarget).get("details");
    try {
      await api("/requests", {
        kind: mode,
        details,
        landlord_id: landlord,
        review_id: review,
      });
      setDone(true);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="narrow contentPage">
      <span className="eyebrow">
        <i className="stroke" />
        Directory support
      </span>
      <h1>{title}</h1>
      {done ? (
        <div className="formPanel" role="status">
          <h3>Request received</h3>
          <p>The moderation team will review your submission.</p>
          <Link href={landlord ? "/landlords/" + landlord : "/discover"}>
            Return to directory
          </Link>
        </div>
      ) : session.loading ? (
        <p>Checking session…</p>
      ) : !session.handle ? (
        <div className="formPanel">
          <p>Sign in to submit your request.</p>
          <Link
            className="button dark"
            href={"/account?next=" + encodeURIComponent(back)}
          >
            Sign in
          </Link>
        </div>
      ) : session.account?.verification_required ? (
        <VerificationGate next={back} />
      ) : (
        <form className="formPanel" onSubmit={submit}>
          <label>
            Details
            <textarea
              name="details"
              minLength={10}
              maxLength={2000}
              rows={6}
              required
              placeholder={
                mode === "profile"
                  ? "Enter the public landlord or organization name, rental location and a source if available."
                  : "Describe the issue and include a public source if available."
              }
            />
          </label>
          <small>
            Exclude personal mailing addresses, private contact details and
            tenant documents.
          </small>
          <button className="button dark" disabled={busy}>
            {busy ? "Sending…" : "Send request"}
          </button>
        </form>
      )}
      {(error || session.error) && (
        <p className="error" role="alert">
          {error || session.error}
        </p>
      )}
    </div>
  );
}
