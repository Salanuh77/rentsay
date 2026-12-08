"use client";
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowRight, UserRound } from "lucide-react";
import { safeNext } from "@/lib/format.mjs";
import { api } from "@/lib/client";
import { useSession, type SessionAccount } from "./Session";
import { EmailSettings } from "./EmailSettings";
import { emailReturnKey, readTabValue, writeTabValue } from "@/lib/account-tab";
const googleReturn = "rentsay.google.return";
export function Account({
  next,
  options,
  googleError,
}: {
  next: string;
  options: { google: boolean; email_verification: boolean } | null;
  googleError: "google" | "reauth" | null;
}) {
  const router = useRouter();
  const session = useSession();
  const [register, setRegister] = useState(false),
    [verificationQueued, setVerificationQueued] = useState(false),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const [recoveredNext, setRecoveredNext] = useState("");
  const destination = safeNext(
    recoveredNext ||
      (googleError === "reauth" && next === "/" ? "/account" : next),
  );
  useEffect(() => {
    if (
      session.account?.verification_required &&
      destination !== "/" &&
      !destination.startsWith("/account")
    ) {
      writeTabValue(emailReturnKey(session.account.handle), destination);
    }
  }, [session.account, destination]);
  useEffect(() => {
    if (googleError) {
      const saved = readTabValue(googleReturn);
      if (saved) setRecoveredNext(safeNext(saved));
      writeTabValue(googleReturn, "");
      return;
    }
    if (session.account) {
      const saved = readTabValue(googleReturn);
      if (saved) {
        writeTabValue(googleReturn, "");
        router.replace(safeNext(saved));
      }
    }
  }, [googleError, session.account, router]);
  function continueWith(account: SessionAccount) {
    session.setAccount(account);
    if (!account.verification_required || destination === "/account/verify") {
      router.replace(destination);
      router.refresh();
    }
  }
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const d = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    try {
      writeTabValue(googleReturn, "");
      const user = await api<SessionAccount>(
        "/auth/" + (register ? "register" : "login"),
        {
          handle: d.get("handle"),
          password: d.get("password"),
          ...(register && options?.email_verification
            ? { email: String(d.get("email") || "").trim() }
            : {}),
        },
      );
      setVerificationQueued(register && !!user.verification_required);
      continueWith(user);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function logout() {
    setBusy(true);
    try {
      await api("/auth/logout", {});
      if (session.handle) writeTabValue(emailReturnKey(session.handle), "");
      session.setAccount(null);
      setRegister(false);
      setError("");
      setVerificationQueued(false);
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
        Tenant account
      </span>
      <h1>
        {session.handle
          ? "Your account"
          : register
            ? "Create an account"
            : "Welcome back"}
      </h1>
      {googleError && (
        <p className="error" role="alert">
          {googleError === "reauth"
            ? session.handle
              ? "Sign out and sign back in before connecting Google to this account."
              : "Sign in again, then choose Connect Google."
            : session.handle
              ? "Google could not be connected to this account. Try again."
              : "Google sign-in didn’t finish. Try again or sign in with your public alias."}
        </p>
      )}
      {session.loading ? (
        <p>Checking session…</p>
      ) : session.handle ? (
        <>
          <section className="formPanel">
            <UserRound />
            <p>
              Signed in as <strong>{session.handle}</strong>.
            </p>
            {session.account?.google_linked ? (
              <p>Google sign-in is connected.</p>
            ) : (
              options?.google && (
                <a
                  className="button light"
                  href="/api/auth/google/start?link=1"
                  onClick={() => writeTabValue(googleReturn, "")}
                >
                  Connect Google
                </a>
              )
            )}
            <button className="button dark" disabled={busy} onClick={logout}>
              Sign out
            </button>
          </section>
          {verificationQueued && session.account?.verification_required && (
            <p role="status">
              Account created. Check your inbox for your verification link.
            </p>
          )}
          {(options?.email_verification ||
            session.account?.email ||
            session.account?.verification_required) &&
            session.account && (
              <EmailSettings
                key={session.account.handle}
                account={session.account}
                onRefresh={async () => {
                  const account = await api<SessionAccount>("/auth/me");
                  session.setAccount(account);
                  if (account.email_verified && destination !== "/") {
                    writeTabValue(emailReturnKey(account.handle), "");
                    router.replace(destination);
                    router.refresh();
                  }
                }}
              />
            )}
          {destination !== "/" &&
            destination !== "/account" &&
            !session.account?.verification_required && (
              <a className="button light accountSection" href={destination}>
                Continue
              </a>
            )}
        </>
      ) : (
        <form onSubmit={submit} className="formPanel">
          {options?.google && (
            <>
              <a
                className="button light googleButton"
                href="/api/auth/google/start"
                onClick={() =>
                  writeTabValue(
                    googleReturn,
                    destination === "/" ? "" : destination,
                  )
                }
              >
                Continue with Google
              </a>
              <small>
                New Google accounts receive a public alias. To keep an existing
                alias, sign in with it first and choose Connect Google.
              </small>
              <div className="authDivider">
                <span>or use a public alias</span>
              </div>
            </>
          )}
          <p>
            {register
              ? "Choose a public alias you want to use for tenant reviews."
              : "Sign in with your public alias to write a review or request a correction."}
          </p>
          <label>
            Public alias
            <input
              name="handle"
              required
              autoComplete="username"
              minLength={3}
              maxLength={30}
              pattern="[a-z0-9_]{3,30}"
              title="3–30 lowercase letters, numbers or underscores"
            />
          </label>
          <label>
            Password
            <input
              name="password"
              required
              type="password"
              autoComplete={register ? "new-password" : "current-password"}
              minLength={register ? 12 : 1}
              maxLength={72}
            />
          </label>
          {register && options?.email_verification && (
            <>
              <label>
                Private email address
                <input
                  type="email"
                  name="email"
                  aria-describedby="registration-email-help"
                  required
                  maxLength={254}
                  autoComplete="email"
                />
              </label>
              <small id="registration-email-help">
                We’ll send you a verification link. Reviews show your public
                alias.
              </small>
            </>
          )}
          {register && (
            <small>
              Use at least 12 characters. Keep private contact details out of
              your alias.
            </small>
          )}
          <button className="button dark" disabled={busy}>
            {busy ? "Please wait…" : register ? "Create account" : "Sign in"}
            <ArrowRight size={16} />
          </button>
          <button
            type="button"
            className="textBtn"
            disabled={busy}
            onClick={() => {
              setError("");
              setRegister(!register);
            }}
          >
            {register
              ? "Already have an account? Sign in"
              : "New here? Create an account"}
          </button>
          {!options && (
            <small>
              Some sign-in options are temporarily unavailable. Refresh to check
              again.
            </small>
          )}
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
