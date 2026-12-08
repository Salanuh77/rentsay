import "server-only";

export function apiOrigin() {
  return (process.env.API_ORIGIN || "http://127.0.0.1:8787").replace(/\/$/, "");
}
export async function read<T>(
  path: string,
): Promise<{ data: T | null; status: number }> {
  try {
    const res = await fetch(apiOrigin() + "/api" + path, {
      cache: "no-store",
      signal: AbortSignal.timeout(8000),
    });
    return {
      data: res.ok ? ((await res.json()) as T) : null,
      status: res.status,
    };
  } catch {
    return { data: null, status: 503 };
  }
}
