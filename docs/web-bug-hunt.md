# Chrome renter-journey audit

Chrome 158.0.8127.108 on Windows reproduced eight failing scenarios in the initial 12-case desktop audit. After the fixes and an additional eligibility regression, all 32 browser executions passed across desktop Chrome and Chrome with a mobile viewport and touch emulation. Thirteen audit scenarios ran in each viewport alongside the three existing tenant journeys. The 26 instrumented executions recorded zero uncaught JavaScript exceptions.

## How to reproduce

From `web/`, install dependencies and build the production server. Select a locally installed Chrome with PowerShell and run the browser suite.

```powershell
npm.cmd ci
npm.cmd run build
$env:PLAYWRIGHT_CHANNEL = 'chrome'
npm.cmd run test:e2e
```

The [audit suite](../web/tests/e2e/renter-audit.spec.ts) uses a Playwright CDP session per case. It collects the browser version, runtime exceptions, console log level counts, and failed HTTP status codes. The width check uses `Page.getLayoutMetrics` after local fonts load. To keep each case's diagnostic attachment in a browsable report, set `PLAYWRIGHT_HTML_OPEN=never` and run `npx playwright test --reporter=html`.

Playwright starts an isolated Next.js application and fixture API on loopback ports 4311 and 4312. The fixtures inject conditions such as a duplicate tenancy, expired session, stalled suggestion and failed basemap. All browser writes in this audit target that fixture. The separate [real-stack smoke test](../web/tests/live-review.mjs) covers account registration, cookie forwarding, database moderation and publication in a disposable PostGIS schema. Mobile browser results cover Chrome touch emulation. Safari and physical iPhones require their own run.

## Reproduced defects and fixes

1. **Keyboard autocomplete and return context.** Search for a manager, press Down and Enter with suggestions visible, then return to the directory. Chrome previously submitted a general query. Escape from a focused suggestion dropped focus on the document body. Selecting a suggestion by pointer discarded its state and query on return. The combobox keeps DOM focus in the input, exposes its active option, and includes the originating search in the selected profile link.
2. **History and geographic radius.** Start with a 5 km search, select 50 km, then use browser Back. The URL restored 5 km while the selector still showed 50. The selector now tracks radius changes from navigation.
3. **Long queries on narrow screens.** A 150-character unbroken search expanded a 320 CSS-pixel page to 1,996 pixels. Long terms and result names now wrap while the Clear filters link remains reachable.
4. **Stale suggestions under latency.** Change the input after the first suggestion appears and delay the second response. The old profile remained selectable under the new query. Editing now clears the previous match immediately, and canceled requests cannot overwrite newer matches.
5. **Missing map coordinates.** A portfolio page with no coordinates occupied a blank map-height panel. Paging to a geocoded property could retain the previous unavailable message. The empty page shows the address list and a compact status, and the next page initializes its own map state.
6. **Map provider recovery.** Block the style request once. Addresses remain usable, and the new Retry map control requests the style again without refreshing the profile or losing pagination.
7. **Review error focus.** Return HTTP 409 after a completed submission. Focus previously remained on the submit button while the error appeared outside the form. The alert now receives focus, and the tenant can edit the existing ratings, text and private dates.
8. **Expired reviewer session.** Return HTTP 401 after a completed draft. The tenant can now sign in in a separate tab and retry from the original form. Retry confirms the signed-in alias and prompts for confirmation if it changed. The draft stays in page memory.

Additional passing exercises cover cursor and state restoration across profile navigation, clearing the cursor after changing state, recovery from a search service outage, native invalid date handling before submission, and a geolocation denial with a usable state selector. Search results also display the API's historical, upcoming or submitted location relationship when applicable.

The eligibility regression checks that the API's documented rental relationship controls both the profile's review links and direct entry to the review form. The unconfirmed relationship page now has a level-one heading. Against the live RentSay preview, Chrome found the correct heading and loaded the brand image at widths of 320, 390 and 1,365 pixels. The same production build passed all 22 frontend unit checks and the browser-to-PostGIS smoke test.
