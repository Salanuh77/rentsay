"""Offline checks for regional source metadata. Run with python -B scripts/regional_registry_test.py."""
import json
from pathlib import Path
import unittest
from unittest.mock import patch
import regional_registry as reg


class RegionalRegistry(unittest.TestCase):
    def test_checked_inventory(self):
        records = [json.loads(p.read_text(encoding="utf8")) for p in (reg.OUT / "states").glob("*.json")]
        self.assertEqual(set(reg.STATES), {r["state"] for r in records})
        self.assertEqual(50, len(records))
        self.assertEqual(50, len({r["endpoint"] for r in records}))
        for r in records:
            with self.subTest(state=r["state"]):
                self.assertEqual("discovery-only", r["ingestion_status"])
                self.assertEqual("pending publisher terms review", r["reuse"]["clearance"])
                self.assertIn(reg.REV, r["catalog_evidence"])
                self.assertTrue(r["publisher_update_frequency"])
                self.assertTrue(r["publisher_evidence"].startswith("https://"))
                self.assertTrue(r["field_mapping"])
                self.assertFalse({"owner", "owners", "mailing_address"}.intersection(r["field_mapping"]))
                if r["layer_type"] == "addresses":
                    self.assertEqual("address geocoding only", r["intended_use"])
                else:
                    self.assertIn("pid", r["field_mapping"])
                if r["format"] == "ArcGIS REST JSON":
                    self.assertGreater(r["upstream_rows"], 0)
                    self.assertIn("returnCountOnly=true", r["count_evidence"])
                    self.assertTrue(r["metadata_url"])
                else:
                    self.assertEqual("OpenAddresses catalog", r["mapping_evidence"])

    def test_field_allowlist_rejects_contact_attributes(self):
        conform = {"owners": [{"name": "name"}], "pid": "BLOCK", "number": "missing",
                   "street": ["dir", "street_name"], "postcode": {"function": "first_non_empty", "field": "zip"}}
        self.assertEqual(reg.direct_fields(conform, ["block","DIR","STREET_NAME","ZIP","name"]),
                         {"pid": "block", "street": ["DIR","STREET_NAME"],
                          "postcode": {"function":"first_non_empty","field":"ZIP"}})

    def test_missing_fields_cannot_pass_live_validation(self):
        layer = {"name":"county","data":"https://example.gov/ArcGIS/rest/services/Parcels/MapServer/0",
                 "protocol":"ESRI","conform":{"pid":"PARCEL_ID"}}
        entry = ((), "sources/us/md/test.json", {}, "parcels", layer)
        with patch.object(reg, "fetch", return_value={"fields":[{"name":"other"}],"capabilities":"Query"}):
            with self.assertRaisesRegex(ValueError,"mapping incompatible"):
                reg.inspect(Path("."),"MD",entry)

    def test_heading_and_host_checks(self):
        self.assertTrue(reg.govt_host("gis.co.davidson.nc.us"))
        self.assertFalse(reg.govt_host("example.gov.invalid.com"))
        self.assertEqual(reg.plain("<b>County</b> &amp; City"), "County & City")


if __name__=="__main__":
    unittest.main()
