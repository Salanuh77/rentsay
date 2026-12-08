"use client";
import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/client";
export type SessionAccount = {
  handle: string;
  email?: string | null;
  email_verified?: boolean;
  google_linked?: boolean;
  verification_required?: boolean;
};
export function useSession() {
  const [account, setAccount] = useState<SessionAccount | null>(null),
    [loading, setLoading] = useState(true),
    [error, setError] = useState("");
  useEffect(() => {
    const c = new AbortController();
    api<SessionAccount>("/auth/me", undefined, c.signal)
      .then((d) => {
        if (!c.signal.aborted) setAccount(d);
      })
      .catch((e) => {
        if (!c.signal.aborted && (!(e instanceof ApiError) || e.status !== 401))
          setError(
            "Unable to check your account. Please refresh and try again.",
          );
      })
      .finally(() => {
        if (!c.signal.aborted) setLoading(false);
      });
    return () => c.abort();
  }, []);
  return {
    account,
    setAccount,
    handle: account?.handle || null,
    loading,
    error,
  };
}
