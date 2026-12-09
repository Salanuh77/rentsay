export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message);
  }
}
export async function api<T>(
  path: string,
  data?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const res = await fetch("/api" + path, {
    method: data === undefined ? "GET" : "POST",
    credentials: "same-origin",
    headers: data === undefined ? {} : { "content-type": "application/json" },
    body: data === undefined ? undefined : JSON.stringify(data),
    cache: "no-store",
    signal,
  });
  const payload = await res.json().catch(() => {
    // A response can be cancelled between receiving headers and reading the body.
    signal?.throwIfAborted();
    if (res.ok && res.status !== 204 && res.status !== 205)
      throw new ApiError("The server returned an incomplete response.", res.status);
    return {};
  });
  signal?.throwIfAborted();
  if (!res.ok)
    throw new ApiError(
      payload.error || "Unable to complete the request.",
      res.status,
    );
  return payload;
}
