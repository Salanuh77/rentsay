# Regional government source discovery

Each [state record](states) describes one local or state government parcel or site-address source. These candidates supplement the scheduled HUD data feeds. Each record carries its reported geographic scope, direct endpoint, source field mapping, publisher evidence, reuse information and verification date. OpenAddresses supplies the source definitions and coverage labels. A county or municipal source covers only its reported area. [OpenAddresses source catalog](https://github.com/openaddresses/openaddresses/tree/08f2201b00b24894417d7b6c276f8e2c49a8d70a/sources/us)

The initial inventory includes 43 parcel candidates and seven address-only candidates. The live checks verified layer fields and positive service counts for 48 ArcGIS endpoints. Montana and New Jersey provide ZIP archives. For these the check verified the archive signature, and the field mapping comes from the catalog. No parcel-owner names, taxpayer mailing addresses, account credentials or row samples are stored.

`discovery-only` means these entries have no ingestion jobs. Use parcel IDs for candidate matching, and address sources for geocoding. Establish an actual rental relationship using independent evidence before connecting a reviewed entity. The source record retains catalog license metadata when present, plus publisher terms links when the layer supplies them. Missing terms and unreported update schedules remain explicit. Publisher row counts and content edits describe observations at the check date.

The source definitions use the included [OpenAddresses BSD license](OPENADDRESSES-LICENSE). The geographic datasets have separate publisher conditions. The [West Virginia Property Assessment portal](https://www.mapwv.gov/property/) confirms its statewide partnership and yearly tax-map update cycle. The [University of Rhode Island Environmental Data Center](https://www.edc.uri.edu/) documents the public GIS hosting program behind the Rhode Island RIGIS source.

## Recheck sources

Clone OpenAddresses outside this project, check out the hash above, and run the [verification script](../../scripts/regional_registry.py) with Python 3.10 or newer.

```sh
python -B scripts/regional_registry.py /path/to/openaddresses
python -B scripts/regional_registry.py /path/to/openaddresses --states MD
python -B scripts/regional_registry_test.py
```

A normal refresh verifies the current selection and exits unsuccessfully if a publisher no longer matches its catalog mapping. Add `--discover` to search that state's other catalog entries. Before accepting a replacement, inspect the issuer, geography, fields and terms. The generator limits concurrency and reads metadata, counts or four archive bytes.
