# New York City rental lotteries

The publisher is [NYC Housing Connect](https://housingconnect.nyc.gov/PublicWeb/search-lotteries). A lottery accepts applications. It does not guarantee an available apartment. The city handles applications, eligibility and deadlines. The [city terms](https://www.nyc.gov/main/terms-of-use) reserve rights in site content, prohibit disruption and disclaim warranties. RentSay retains selected factual fields and links to the official advertisement. It does not copy photos, logos, marketing copy, application forms, contact information, income questionnaires or applicant records. No publisher endorsement or general license to reproduce the site is implied.

## Source selection and field checks

A signed-out browser on December 9, 2026 showed the public application using an anonymous search and a public detail request per lottery. The adapter makes those same requests, without a login or applicant information. These are public website responses, with no guaranteed developer API contract. The city also publishes [lottery-level open data](https://data.cityofnewyork.us/d/vy5i-a666) and [building-level open data](https://data.cityofnewyork.us/d/nibs-na6y). Those historical exports include filled lotteries, unit counts and AMI distributions. They omit mini lotteries and do not provide the current per-unit rent evidence needed here.

Only entries in the rentals array with rental property type 2 and consistent advertisement ID, type and deadline can publish. Unit rows must identify a single building by address and city within the advertisement. The adapter rejects non-NY states, missing ZIPs, sale prices, unsupported layouts, invalid rent precision and ambiguous unit addresses. Only actualRent supplies the monthly amount. The unit layout gives bedrooms and the regulatory AMI percentage describes eligibility. Household income limits never supply a price. An unknown AMI leaves restriction status unspecified. A studio has zero bedrooms. Duplicate bedroom, rent and AMI combinations collapse. One application URL can legitimately cover multiple buildings.

A property link requires one NY property with the matching five-digit ZIP and normalized full street. Normalization preserves direction, apartment designations and Queens house-number hyphens. There is no proximity or name matching. The view rechecks identity and duplicates on every read. Only documented or verified current owner, manager, landlord or housing authority relationships from enabled sources on visible profiles appear. An unmatched opportunity remains in the directory with no landlord attribution.

## Running and auditing

Apply migrations with the deployment migrator, including 032. Run `go run ./cmd/import-nyrentals` with the configured writer connection for a manual refresh. Worker refreshes are due every six hours. A seven-minute database lease prevents overlap even for manual runs. A fetch error keeps the last committed snapshot and schedules a later retry. Reads stop at midnight New York time after the deadline, or after twelve hours without a successful check, whichever occurs first. Each request has a 25-second timeout and 16 MiB limit. Reads are sequential with a half-second interval and a six-minute overall budget.

The local validation on December 9 found 41 rental application URLs. Forty passed all checks, yielding 41 building offers, nine linked to current documented landlord profiles. Advertisement 7717 supplied US in the state field and was excluded. Lottery 7749 covered two addresses. [110 Maiden Lane](https://housingconnect.nyc.gov/PublicWeb/details/7762) listed a studio at $2,063 per month and 80% AMI with a January 28, 2027 deadline. Counts change with the source and directory.

    SELECT count(*) AS building_offers, count(DISTINCT url) AS lottery_applications,
           count(property_id) AS matched_properties,
           count(*) FILTER (WHERE jsonb_array_length(landlords)>0) AS with_landlords
    FROM current_ny_rental_opportunities;

[New York State HCR](https://hcr.ny.gov/lotteries) separately directs applicants to [NYS Housing Search](https://housingsearch.hcr.ny.gov/housing/s/). Its guest portal mixes rentals, cooperatives, lotteries and waitlists. It is a referral only. No statewide feed with verified building-level monthly rental terms was established.

For a live source check with the web dependencies installed, run `node web/scripts/verify-ny-housing-connect.mjs` from the repository root. Supply a currently active numeric lottery ID as the last argument to choose a specific advertisement. The script opens the anonymous public search and one detail page in Chrome, then prints only the count, official link, deadline and building rent facts.
