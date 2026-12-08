"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowRight, UserRound } from "lucide-react";
import { safeNext } from "@/lib/format.mjs";
import { api } from "@/lib/client";
import { useSession } from "./Session";
export function Account({ next }: { next: string }) {
  const router = useRouter();
  const session = useSession();
  const [register, setRegister] = useState(false),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const d = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    try {
      await api("/auth/" + (register ? "register" : "login"), {
        handle: d.get("handle"),
        password: d.get("password"),
      });
      router.replace(safeNext(next));
      router.refresh();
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
      session.setHandle(null);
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
      {session.loading ? (
        <p>Checking session…</p>
      ) : session.handle ? (
        <section className="formPanel">
          <UserRound />
          <p>
            Signed in as <strong>{session.handle}</strong>.
          </p>
          <button className="button dark" disabled={busy} onClick={logout}>
            Sign out
          </button>
        </section>
      ) : (
        <form onSubmit={submit} className="formPanel">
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
            onClick={() => {
              setError("");
              setRegister(!register);
            }}
          >
            {register
              ? "Already have an account? Sign in"
              : "New here? Create an account"}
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
