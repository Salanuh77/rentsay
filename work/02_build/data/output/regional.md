# Regional source investigation

[The regional registry](../../../../registry/regional/README.md) covers all 50 states with 50 unique government GIS endpoints. Live metadata checks verified field mappings and positive anonymous query counts for 48 ArcGIS layers. Two official ZIP downloads passed a signature check. Their interior schemas remain unverified.

The records comprise 43 parcel sources and seven address-only sources. Thirteen catalog entries have statewide geographic scope. The remainder cover named counties, cities or boroughs. The catalog labels them discovery-only. Rights clearance, geography validation and independent evidence of a landlord or manager are prerequisites for enabling a source as an ingestion job.

The generator pinned its OpenAddresses checkout and stores the upstream declaration and publisher metadata URL in each record. [Refresh script](../../../../scripts/regional_registry.py) · [Offline integrity tests](../../../../scripts/regional_registry_test.py)
