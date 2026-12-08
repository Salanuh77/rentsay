pass

The production Next.js build, TypeScript check, 22 unit checks and six desktop/mobile Playwright scenarios passed. A real-browser integration test registered a pseudonymous account, submitted a review and category rating through the web proxy to Go and PostGIS, confirmed it stayed pending, approved it through the staff endpoint, then verified the visible review and updated aggregate. The disposable test schema was removed.

Live browser checks confirmed exact viewport width at 320, 390 and 1,365 pixels. A real Annapolis housing authority profile rendered 50 MapLibre markers and received HTTP 200 basemap responses with OpenStreetMap attribution. Desktop and mobile screenshots were inspected after correcting the mobile header.

The follow-up [Chrome renter-journey audit](../../../../docs/web-bug-hunt.md) reproduced eight failing scenarios. All 32 desktop/mobile executions passed after correction and the addition of the documented-rental-role regression, including 26 DevTools Protocol checks for uncaught runtime exceptions.

The expanded contribution suite passes 33 unit checks and 44 desktop/mobile Playwright executions in installed Chrome. The production build includes the typed contribution form, searchable rental property pages, community evidence receipts and state source pages. A fresh read-only Chrome DevTools audit of 11 routes at 320, 768 and 1,365 pixels produced zero findings across 33 route/viewport combinations.

The isolated real-stack browser test confirmed that property ratings stay private during moderation, then appear in the correct property's published average and count. A signed-in renter submitted a new address for an existing manager. The test confirmed that search excluded it while pending and returned it with its manager relationship after approval. The test removed its disposable PostGIS schema.

The read-only pilot Playwright suite passed all six desktop and mobile Chrome checks against the real local directory on port 3000.

The Discover, photography and sponsorship increment passed 36 web unit checks and 64 Playwright desktop/mobile executions, including ZIP fallback, preserved root filters, tenant-facing entity labels, state-specific photos, source and license links, failed publisher media, private inquiry recovery and paid-placement referral routing.

All ten read-only pilot checks passed against the real local services. Installed Chrome decoded 960-pixel street photographs at 66 12th St S in Minneapolis and 270 13th St in Oakland and a 480-pixel aerial image near 1621 Harrison St in Oakland at mobile and desktop widths. The Chrome DevTools audit checked 51 public route/viewport combinations and reported zero findings.

The final group-filter build passed the production compile, 36 unit checks, 66 fixture-backed browser executions and 16 read-only pilot checks with the Go API on port 8790. Live desktop and mobile Chrome confirmed that the default list begins with individuals, and that companies and housing authorities are directly reachable. The real Chrome/PostGIS account, review moderation and rental contribution workflow also passed.

Installed Chrome verified the deployed Oakland record at 1621 Harrison St. The USGS NAIP photograph decoded at 480 × 270 pixels. Google received its first embed request after the Street View button was clicked, returned HTTP 200 and delivered visible panorama tiles. The embedded panorama labels its nearby viewpoint 1600 Harrison St, Oakland. Visual inspection confirmed both street-level and overhead imagery. The focused [pilot imagery checks](../../../../web/tests/pilot/oakland-imagery.spec.ts) disable network traces, recordings and automatic screenshots.

Mobile Chrome exposed a first-click failure during page startup. The Street View button now stays disabled until its handler is ready. With Next.js script delivery deliberately delayed, both desktop and mobile Chrome confirmed zero embed requests before activation and exactly one after the first click.

The account and missing-property increments passed a production build, 37 frontend unit tests and 82 desktop/mobile Playwright executions in an isolated checkout. Browser fixtures exercised Google consent and cancellation, linking to an existing alias, reauthentication, email registration and resend, expired links, confirmation after signing in, and the original contribution destination. Empty property searches retained the address and state through sign-in, accepted edits and returned to the original search after moderation intake. An empty photo search provided access to all address records.

Rental portal checks passed the production web build, 38 frontend unit tests, eight Gherkin examples (32 steps) and six desktop/mobile Chrome executions covering coverage routes. Static portal links also remained usable when a state's source API was unavailable.

The renter-first redesign passed the production build and TypeScript check, all 38 frontend unit tests and all 100 headed desktop/mobile Playwright executions. The 320px regression compares content to the available viewport after the vertical scrollbar. National coverage gives distinct accessible names to the rental-program and landlord-directory links. Chrome DevTools checked 17 public routes at 320, 768 and 1365 pixels against real public API data with zero findings. Independent headed screenshots at 1440, 390 and 320 pixels confirmed decoded, credited building imagery.

The portfolio album production build passed TypeScript and all 42 web unit tests passed. Four desktop/mobile fixture executions covered cursor, keyboard and thumbnail navigation, current and historical scope, empty imagery and mapped alternatives. Two more checked the portfolio-to-review flow. Desktop and mobile Chrome both decoded distinct Blackstone Apartments photographs from Wikimedia Commons using the real local Go API and PostGIS records, verified source and license links, and confirmed the full image fit.

The landlord-first release at `fab007a` passed the production Next.js build, 42 unit tests and 112 fixture tests in installed Chrome across desktop and mobile. A read-only Chrome DevTools audit exercised 18 routes at widths of 320, 768 and 1365 pixels against the real local Go service with zero findings. Four read-only pilot executions checked directory navigation, address-matched photos, attribution and license links across the two device profiles. The desktop and phone screenshots are in `.local/landlord-directory-screenshots/`.

The sourced building amenity and address-linked review increment passed production Next.js/TypeScript, 45 web unit checks and four focused installed-Chrome executions across mobile and desktop. Database-backed Go/Gherkin checks covered publication, rejection, scoped scores and address provenance. A local official-source import returned 16 Seattle facts and 2,800 NYC facts in the first parcel batch.
