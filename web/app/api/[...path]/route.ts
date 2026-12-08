import { apiOrigin } from "@/lib/server";
import { canForwardWrite } from "@/lib/origin.mjs";
import { NextRequest } from "next/server";

type Params = { params: Promise<{ path: string[] }> };
async function forward(request: NextRequest, { params }: Params) {
  const { path } = await params;
  if (path.some((part) => !part || !/^[a-zA-Z0-9_-]+$/.test(part)))
    return Response.json({ error: "Invalid API route." }, { status: 400 });
  if (request.method !== "GET" && request.method !== "HEAD") {
    const origin = request.headers.get("origin");
    if (
      !canForwardWrite(
        origin,
        request.headers.get("sec-fetch-site"),
        request.headers.get("host"),
        request.nextUrl.protocol,
        process.env.PUBLIC_ORIGIN,
      )
    )
      return Response.json(
        { error: "Cross-origin submission denied." },
        { status: 403 },
      );
  }
  const headers = new Headers();
  const sponsorVisit = /^sponsorships\/[1-9]\d*\/visit$/.test(path.join("/"));
  const googleStart = path.join("/") === "auth/google/start";
  const googleCallback = path.join("/") === "auth/google/callback";
  if (sponsorVisit) {
    for (const key of ["sec-purpose", "purpose"]) {
      const value = request.headers.get(key);
      if (value) headers.set(key, value);
    }
  }
  if (process.env.TRUST_EDGE_XFF === "true") {
    const forwarded = request.headers.get("x-forwarded-for");
    if (forwarded) headers.set("x-forwarded-for", forwarded);
  }
  for (const key of [
    "cookie",
    "content-type",
    "accept",
    "authorization",
    "x-read-consistency",
    "sec-fetch-site",
    "origin",
  ]) {
    const value = request.headers.get(key);
    if (value) headers.set(key, value);
  }
  const target =
    apiOrigin() +
    "/api/" +
    path.map(encodeURIComponent).join("/") +
    request.nextUrl.search;
  try {
    const upstream = await fetch(target, {
      method: request.method,
      headers,
      body:
        request.method === "GET" || request.method === "HEAD"
          ? undefined
          : request.body,
      duplex: "half",
      redirect: "manual",
      cache: "no-store",
      signal: AbortSignal.timeout(15000),
    } as RequestInit);
    const reply = new Headers({
      "cache-control": "no-store",
      "content-type":
        upstream.headers.get("content-type") || "application/json",
    });
    reply.set("x-content-type-options", "nosniff");
    if (googleStart || googleCallback) {
      reply.set("referrer-policy", "no-referrer");
      if (upstream.status >= 300 && upstream.status < 400) {
        const location = upstream.headers.get("location") || "";
        const url = URL.parse(location);
        const valid = googleStart
          ? (request.nextUrl.searchParams.get("link") === "1" &&
              location === "/account?auth_error=reauth") ||
            (url?.origin === "https://accounts.google.com" &&
              !url.username &&
              !url.password &&
              url.pathname === "/o/oauth2/v2/auth")
          : ["/account", "/account?auth_error=google"].includes(location);
        if (!valid)
          return Response.json(
            { error: "Google sign-in could not be completed." },
            { status: 502 },
          );
        reply.set("location", location);
      }
    }
    if (sponsorVisit && upstream.status >= 300 && upstream.status < 400) {
      const location = URL.parse(upstream.headers.get("location") || "");
      if (
        !location ||
        location.protocol !== "https:" ||
        location.username ||
        location.password
      )
        return Response.json(
          { error: "Sponsor destination unavailable." },
          { status: 502 },
        );
      reply.set("location", location.href);
    }
    for (const key of ["content-disposition", "content-security-policy"]) {
      const value = upstream.headers.get(key);
      if (value) reply.set(key, value);
    }
    if (upstream.headers.get("content-type")?.includes("application/pdf")) {
      reply.set(
        "content-disposition",
        'attachment; filename="tenancy-evidence.pdf"',
      );
      reply.set("content-security-policy", "sandbox; default-src 'none'");
    }
    for (const cookie of upstream.headers.getSetCookie())
      reply.append("set-cookie", cookie);
    return new Response(
      (googleStart || googleCallback) && reply.has("location")
        ? null
        : upstream.body,
      {
        status: upstream.status,
        headers: reply,
      },
    );
  } catch {
    return Response.json(
      { error: "The directory service is temporarily unavailable." },
      { status: 503 },
    );
  }
}
export { forward as GET, forward as POST, forward as PATCH, forward as DELETE };
