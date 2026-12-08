# Tenant web application handoff

The [Next.js application](../../../../web/app) serves discovery, all-state coverage, landlord portfolios, pseudonymous accounts, reviews and correction requests. Its [shared components](../../../../web/components) include accessible address lists, source attribution, MapLibre portfolios and optional private evidence uploads. The [UX skill](../../../../.agents/skills/landlord-discovery-ux/SKILL.md) records the source research behind those flows.

The server reads `API_ORIGIN` at runtime. Set `PUBLIC_ORIGIN` to the external browser origin on both the web and Go services. The web proxy forwards client IP chains only when `TRUST_EDGE_XFF=true` and the deployment has a trusted edge that replaces incoming forwarding headers. Public map tiles default to OpenFreeMap. Set `NEXT_PUBLIC_MAP_STYLE` when building the frontend to supply another MapLibre style.

From the web directory, run `npm ci`, `npm run build`, `npm test` and `npm run test:e2e`. Playwright needs Chromium installed. The browser suite uses an isolated API fixture. With a distinct `TEST_DATABASE_URL`, Go and psql available, run `node tests/live-review.mjs` to exercise an actual account and the full moderation path in a disposable PostGIS schema.

The local preview at http://localhost:3000 reads the real Go API. Desktop, mobile and portfolio screenshots are in the ignored .local folder so local captures stay outside source control. Private storage integration requires the operator's bucket configuration.

The [contribution form](../../../../web/components/ContributionForm.tsx) accepts standalone landlords or properties, new landlord/property pairs and new or existing records on either side of a claimed relationship. It offers duplicate lookup, preserves selected records through sign-in and returns a moderation receipt. The public [property directory](../../../../web/app/properties) links portfolio addresses to relationship provenance, approved community evidence, per-category averages and the number of published ratings behind each one. The review form saves eight optional property-specific categories separately from the landlord's scores.

The latest local preview uses the Go API on port 8788. Desktop and mobile evidence from the 33-page live Chrome audit is in `.local/browser-audit-contributions`. The [browser flows](../../../../web/tests/e2e/contributions.spec.ts) and [isolated Postgres smoke test](../../../../web/tests/live-review.mjs) cover renter submission, moderation and publication.

For a running pilot, set `RENTSAY_PILOT_ORIGIN` to its HTTP(S) origin and run `npm run test:pilot` from `web`. The [pilot suite](../../../../web/tests/pilot/public.spec.ts) exercises actual public records, their relationship sources and the sign-in gate in desktop and mobile Chrome. It requires an installed Chrome browser and a populated pilot.

The root URL opens Discover with the original search and filter parameters. The national map remains at `/atlas`. Discover features address-matched photographs nationally and within a selected state, and `/properties?has_photo=1` browses the photographed directory. Public address and portfolio pages attribute the source, license and address evidence for each street photograph. Geocoded properties can also show a separately labeled aerial view.

Discover offers direct filters for individual landlords, companies and housing authorities. Selecting a group preserves the active search and location and restarts pagination. Opening a profile and returning retains the selected group.

Local businesses can submit private inquiries at `/advertise`. Eligible paid sponsorships appear beside geographically matched Discover results. Clicks use the approved sponsor referral endpoint. The public pilot suite opens the inquiry form without submitting data.

The account page reads Google and email availability from `GET /api/auth/options`. It supports alias/password sign-in, Google consent, explicit Google linking to an existing alias, private email verification and resend. Verification links open `/account/verify` with the token in the fragment. Confirmation requires the requesting account and an explicit click. A renter returning after sign-in can resume their original contribution.

Set `PUBLIC_ORIGIN` to the HTTPS site origin and configure `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` on the Go API. Register the exact redirect URI `<PUBLIC_ORIGIN>/api/auth/google/callback` in Google Cloud. Email verification requires `AUTH_EMAIL_VERIFICATION=true` on the API and worker, the same public origin and a running worker with `SMTP_HOST`, `SMTP_PORT` and `SMTP_FROM`. Configure `SMTP_USERNAME` and `SMTP_PASSWORD` when the mail relay uses authentication. The web service uses its existing server-side API origin.

An empty property search offers an editable, moderated missing-property submission and an overview of the selected state's public sources. Address, city or ZIP queries and the selected state persist through sign-in. The application reconstructs the return link from recognized local property search parameters. A photo-only search first offers all matching address records.
