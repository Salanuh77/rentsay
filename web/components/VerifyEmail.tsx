"use client";
import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { api, ApiError } from "@/lib/client";
import { emailReturnKey, readTabValue, writeTabValue } from "@/lib/account-tab";
import { safeNext } from "@/lib/format.mjs";
import { useSession } from "./Session";

const pendingLink = "rentsay.email.verification";
const accountPath = "/account?next=%2Faccount%2Fverify";
export function VerifyEmail() {
  const session = useSession();
  const heading = useRef<HTMLHeadingElement>(null);
  const [returnTo, setReturnTo] = useState("/account");
  const [token, setToken] = useState<string | null>(null),
    [busy, setBusy] = useState(false),
    [done, setDone] = useState(false),
    [error, setError] = useState(""),
    [expiredSession, setExpiredSession] = useState(false);
  useEffect(() => {
    if (done) heading.current?.focus();
  }, [done]);
  useEffect(() => {
    function load() {
      const incoming = new URLSearchParams(location.hash.slice(1)).get("token");
      if (incoming) {
        setToken(incoming);
        setError("");
        setDone(false);
        setExpiredSession(false);
        if (writeTabValue(pendingLink, incoming))
          window.history.replaceState(
            window.history.state,
            "",
            location.pathname + location.search,
          );
      } else setToken(readTabValue(pendingLink));
    }
    load();
    window.addEventListener("hashchange", load);
    return () => window.removeEventListener("hashchange", load);
  }, []);
  async function confirm() {
    if (!token || busy) return;
    setBusy(true);
    setError("");
    try {
      await api("/auth/email/verify", { token });
      if (session.handle) {
        const key = emailReturnKey(session.handle),
          previous = readTabValue(key);
        if (previous) setReturnTo(safeNext(previous));
        writeTabValue(key, "");
      }
      writeTabValue(pendingLink, "");
      setToken("");
      setDone(true);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) setExpiredSession(true);
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="narrow contentPage">
      <span className="eyebrow">
        <i className="stroke" />
        Tenant account
      </span>
      <h1 ref={heading} tabIndex={-1}>
        {done ? "Email verified" : "Verify your email"}
      </h1>
      <div className="formPanel">
        {done ? (
          <>
            <p>
              Your email address is confirmed. You can return to your account or
              continue in the tab where you started.
            </p>
            <Link className="button dark" href={returnTo}>
              {returnTo === "/account"
                ? "Return to account"
                : "Continue where you left off"}
            </Link>
          </>
        ) : token === null || session.loading ? (
          <p>Checking your verification link…</p>
        ) : !token ? (
          <>
            <p>
              Open the latest link from your verification email. You can request
              another from your account.
            </p>
            <Link className="button light" href="/account">
              Open account
            </Link>
          </>
        ) : !session.handle || expiredSession ? (
          <>
            <p>
              Sign in to the RentSay account that requested this verification
              email.
            </p>
            <Link className="button dark" href={accountPath}>
              Sign in to verify
            </Link>
          </>
        ) : (
          <>
            <p>
              Confirm the private email address requested for{" "}
              <strong>{session.handle}</strong>.
            </p>
            <button className="button dark" disabled={busy} onClick={confirm}>
              {busy ? "Verifying…" : "Confirm email address"}
            </button>
            <Link className="arrowLink" href={accountPath}>
              Manage account or request a new link
            </Link>
          </>
        )}
        {(error || session.error) && (
          <p className="error" role="alert">
            {error || session.error}
          </p>
        )}
      </div>
    </div>
  );
}
