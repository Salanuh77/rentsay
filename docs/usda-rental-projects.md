# USDA active rural rental projects

USDA Rural Development publishes its active family, elderly and farm-labor rental housing projects under Section 515 and Section 514. The report's management-agent field identifies responsibility for a project. The project's unit and vacancy totals are program statistics. RentSay uses the report as a rental-building inventory and shows the project manager when named. [USDA publisher and report dictionary](https://www.sc.egov.usda.gov/data/MFH_section_515.html) · [Federal data catalog](https://catalog.data.gov/dataset/usda-rural-development-multifamily-section-515-rural-rental-housing-and-section-514-farm-l)

## Source and matching

The worker follows the newest dated **Active Projects** workbook linked from the USDA index. It checks the required worksheet, fields and report date on each row, and bounds both the downloaded file and its uncompressed size. The publisher offers the files for public use. Some catalog links still point to an older CSV. The dated November 17, 2026 workbook supplied the counts below. [November 2026 release](https://www.sc.egov.usda.gov/data/files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-2026-11-17.xlsx)

- Each source row is identified by its MFIS project key. The importer preserves leading zeroes. Repeated identical rows count once and conflicting identities are withheld.
- A project needs a supported US state, a nonempty municipality, ZIP, a numbered site address and a positive unit count. Ambiguous multiline addresses, postal boxes and incomplete or conflicting records stay out of public results.
- Property matching requires an unambiguous state, city, ZIP and street address. Standard suffix abbreviations are normalized and street numbers, ranges and unit labels remain significant. A shared transaction lock serializes address matching with the Boston importer. An existing point takes precedence over a new USDA point for a reused property.
- USDA names a management agent. RentSay uses the neutral management-agent label where the publisher's name does not establish an entity type. The relationship is scoped to the project and named agent since the file has no global management-company identifier. A changed or withdrawn source relationship remains visible as history.
- A project can appear with its site location when the manager is unknown. Project reports exclude tenant records, contact details and mailing addresses. They feed a separate public-record directory.

## Refresh and validation

The worker checks once per day across replicas and detects a newer dated workbook. A smaller-than-expected national release or a malformed file preserves the existing transaction. Each state's source entry reports its own upstream and accepted counts. Install migration 019 before running the new worker. Run `go run ./cmd/import-usda-rentals -force` to reconcile the dated workbook on demand. Production images provide the `import-usda-rentals` binary.

A December 8, 2026 local run read 12,394 rows. Of these, 12,290 named a supported state. The importer resolved 9,964 projects across all 50 states, including 48 in Massachusetts and 340 in New York. The other 2,326 supported-state rows could not be published under the identity and address rules. There were 9,862 current named-manager associations and all 9,964 resolved properties had a point. The importer reused 2,067 existing property rows and created 7,897 new properties. A forced second run returned the same counts. The next scheduled invocation skipped the current release.

In the Massachusetts local catalog the two imports increased the property count from 4,453 to 8,799. Boston assessments added 4,302 properties. USDA added 44 properties and matched four previously known Massachusetts addresses. [Boston import details](boston-assessments.md)

## Dated project statistics

The November 17, 2026 workbook linked 9,964 distinct properties across 50 states in the local catalog. The matched projects reported 316,280 total units. Of those sites, 6,706 reported at least one vacancy, totaling 22,563 reported vacant units. Massachusetts accounted for 22 such properties and 48 reported vacancies. These counts apply to that release. They provide historical context only. Current availability, a specific unit, asking rent and how to apply all require a separate verified source.

The importer reads the project name, report date, project size, vacancy count and total units in each one- through six-bedroom category. It retains a zero vacancy count and uses null when the reported value is missing, negative or exceeds the project size. The API lists positive bedroom group counts and omits invalid mixes. A gap between the summed groups and project size stays unclassified. Bedroom counts describe the project overall. [USDA field definitions](https://www.sc.egov.usda.gov/data/files/MFH_Section_515/ActiveProjects/USDA-RUR.PDF)

- `GET /api/properties/{id}` includes `usda_projects`, an array of reports containing `project_id`, `project_name`, `report_date`, `total_units`, `vacant_units`, `unit_mix` and `source_url`. Each group in `unit_mix` has integer `bedrooms` and `units`.
- `GET /api/usda-projects?state=MA&limit=24` lists distinct properties with a positive reported vacancy count. Omit the state for national coverage. Supply the numeric `next_cursor` as `cursor` to continue. A null cursor ends the sequence. The page limit is 1 to 100.
- Migration 029 and the API/worker grants must be installed before the release. An empty facts table triggers automatic reconciliation on the next worker run, even if the report date was already checked. To run the same bounded refresh in a deployed Compose worker, use `docker exec landlord-atlas-worker-1 import-usda-rentals`. The importer has a ten-minute time limit and transaction-level advisory lock. The transaction replaces stale or unmatched reports without creating rental advertisements. A second invocation skips an unchanged current release.
