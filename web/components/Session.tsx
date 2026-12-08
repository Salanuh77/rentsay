"use client";
import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/client";
export function useSession() {
  const [handle, setHandle] = useState<string | null>(null),
    [loading, setLoading] = useState(true),
    [error, setError] = useState("");
  useEffect(() => {
    const c = new AbortController();
    api<{ handle: string }>("/auth/me", undefined, c.signal)
      .then((d) => setHandle(d.handle))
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
  return { handle, setHandle, loading, error };
}
