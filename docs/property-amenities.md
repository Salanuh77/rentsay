# Property amenities and renter ratings

Each published landlord review can identify a rental address. Its optional property ratings contribute to that address’s averages. The landlord’s overall rating and management-category scores stay attached to the landlord. A published review shows the rental street address, city and state when selected. Tenancy months stay private. Removing a review from publication also removes its property ratings from the public averages.

The building page links its official amenity descriptions to the source. Seattle’s “Source checked” date records when RentSay retrieved the property page. NYC’s “Publisher updated” date comes from the PLUTO dataset version. Laundry, parking, elevators, accessibility and internet can each receive renter ratings even when the publisher supplies no corresponding description.

## Seattle Housing Authority

The importer reads the published address, ZIP, laundry, accessibility, elevator and parking fields for four SHA properties. It requires one matching RentSay record at the full Seattle street address and ZIP. An ambiguous match is skipped. Each complete refresh replaces the prior SHA facts. A failed publisher request preserves the previous dated snapshot. The worker checks daily and refreshes weekly. Run `go run ./cmd/import-property-amenities` for an immediate refresh. [Cedarvale House](https://www.seattlehousing.org/housing/sha-housing/property/cedarvale-house) · [Jackson Park House](https://www.seattlehousing.org/housing/sha-housing/property/jackson-park-house) · [Lake City House](https://www.seattlehousing.org/housing/sha-housing/property/lake-city-house) · [Stewart Manor](https://www.seattlehousing.org/housing/sha-housing/property/stewart-manor)

## NYC Department of City Planning

The scheduled PLUTO import joins the HPD rental’s borough-block-lot identifier to the official tax-lot record. It publishes explicit elevator apartment or walk-up classifications and positive garage floor area for single-building lots. The description identifies the source of the classification. Garage floor area leaves tenant access, fees and space availability unknown. A refreshed record removes facts no longer supported. `go run ./cmd/import-nyc-owners -coordinates-only` processes up to 6,000 pending or changed lots per run. [NYC building classification codes](https://www.nyc.gov/assets/finance/jump/hlpbldgcode.html) · [PLUTO data dictionary](https://s-media.nyc.gov/agencies/dcp/assets/files/pdf/data-tools/bytes/pluto_datadictionary.pdf)
