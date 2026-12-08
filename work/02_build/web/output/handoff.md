# Tenant web application handoff

The [Next.js application](../../../../web/app) serves discovery, all-state coverage, landlord portfolios, pseudonymous accounts, reviews and correction requests. Its [shared components](../../../../web/components) include accessible address lists, source attribution, MapLibre portfolios and optional private evidence uploads. The [UX skill](../../../../.agents/skills/landlord-discovery-ux/SKILL.md) records the source research behind those flows.

The server reads `API_ORIGIN` at runtime. Set `PUBLIC_ORIGIN` to the external browser origin on both the web and Go services. The web proxy forwards client IP chains only when `TRUST_EDGE_XFF=true` and the deployment has a trusted edge that replaces incoming forwarding headers. Public map tiles default to OpenFreeMap. Set `NEXT_PUBLIC_MAP_STYLE` when building the frontend to supply another MapLibre style.

From the web directory, run `npm ci`, `npm run build`, `npm test` and `npm run test:e2e`. Playwright needs Chromium installed. The browser suite uses an isolated API fixture. With a distinct `TEST_DATABASE_URL`, Go and psql available, run `node tests/live-review.mjs` to exercise an actual account and the full moderation path in a disposable PostGIS schema.

The local preview at http://localhost:3000 reads the real Go API. Desktop, mobile and portfolio screenshots are in the ignored .local folder so local captures stay outside source control. Private storage integration requires the operator's bucket configuration.
