---
name: rentsay-browser-qa
description: Hunt and regress browser-visible bugs in RentSay using Playwright and Chrome DevTools Protocol, including rental searches, form recovery, maps, responsive layout and private review flows.
---

Read the [tenant discovery skill](../landlord-discovery-ux/SKILL.md) when a defect changes which landlord, time period or evidence a renter sees. Run from the repository root. Use the installed Chrome channel by default; specify a different Chromium channel only if recorded in the handoff.

1. Start the target and run `node .agents/skills/rentsay-browser-qa/scripts/audit.mjs --url http://localhost:3000`. The script opens clean browser contexts, captures runtime errors and failed requests, reads Chrome's accessibility tree and layout metrics, and checks public pages at three viewport sizes. Its JSON report goes to .local/browser-audit. Pass --out to preserve a second run or --screenshots for visual evidence.
2. From web run `npm run build`, `npm test` and `npm run test:e2e` with PLAYWRIGHT_CHANNEL set to chrome. For a deployed pilot, set RENTSAY_PILOT_ORIGIN to its HTTPS origin and run `npm run test:pilot -- --headed --workers=1` to watch the live, read-only directory, property evidence and account-gate tests. Read the failing interaction's test and distinguish a broken control from a stale selector. Retry with one worker or a headed browser for an interaction timing problem.
3. For account and review submissions, use a disposable TEST_DATABASE_URL and run `node tests/live-review.mjs` in web. Verify the private month values in the database, the pending review's absence from the public profile, and the published aggregate after the moderator decision. Use public read-only probes for production.
4. Reproduce keyboard selection, a browser Back traversal after changing a filter, a slow suggestion response that arrives out of sequence, a denied location request, a failed map style and a review validation failure. At 320 px, inspect the longest term and error messages. Check both empty and loaded results.
5. Record each demonstrated failure with browser version, page, minimal actions, expected and actual behavior, the test that failed before the fix, and the result after the fix. Record external basemap failures separately from app exceptions. Read the small JSON summary before opening traces; traces may include bodies and cookies from the disposable fixture.

## Rental release check

Run `node web/scripts/verify-rental-directory.mjs https://rentsay.com` with Chrome installed. Set `HEADED=1` for a visible run. The check walks every results page in both markets, compares rendered rents and exact publisher, property and landlord links with the public API, and watches for Chrome exceptions and HTTP 5xx responses. Review the separate counts for addresses, unique application links, advertised rents and evidenced landlord connections. A multi-address lottery can have more than one listing. Rerun if a scheduled refresh changed the inventory midway through the check.
