"use client";
import { useState, type FormEvent } from "react";
import { api } from "@/lib/client";
import type { SessionAccount } from "./Session";

export function EmailSettings({
  account,
  onRefresh,
}: {
  account: SessionAccount;
  onRefresh: () => Promise<void>;
}) {
  const [email, setEmail] = useState(account.email || "");
  const [busy, setBusy] = useState(false),
    [message, setMessage] = useState(""),
    [error, setError] = useState("");
  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    try {
      await api("/auth/email/request", { email: email.trim() });
      setMessage(
        "Verification email requested. Check your inbox for the latest link.",
      );
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function check() {
    setBusy(true);
    setError("");
    setMessage("");
    try {
      await onRefresh();
      setMessage("Check your inbox and confirm the latest verification link.");
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="formPanel accountSection">
      <h2>
        {account.email_verified ? "Verified email" : "Email verification"}
      </h2>
      {account.email_verified ? (
        <p>{account.email || "Your email address is verified."}</p>
      ) : (
        <>
          <p>
            {account.verification_required
              ? "Confirm your email to post on RentSay."
              : "You can add a private, verified email address to your account."}
          </p>
          <form onSubmit={send} className="accountFields">
            <label>
              Private email address
              <input
                type="email"
                autoComplete="email"
                required
                maxLength={254}
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </label>
            <button type="submit" className="button light" disabled={busy}>
              {account.email
                ? "Resend verification email"
                : "Send verification email"}
            </button>
          </form>
          {(account.email || message) && (
            <button
              type="button"
              className="textBtn"
              disabled={busy}
              onClick={check}
            >
              I’ve verified my email
            </button>
          )}
        </>
      )}
      {message && !account.email_verified && <p role="status">{message}</p>}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
