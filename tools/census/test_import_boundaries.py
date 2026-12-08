from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import zipfile

from import_boundaries import fields, product_url, unpack


class CensusSourcesTest(unittest.TestCase):
    def test_paths_are_fixed_to_publisher_products(self):
        self.assertTrue(product_url("tiger", 2025, "cd119", "11").endswith("/CD/tl_2025_11_cd119.zip"))
        self.assertTrue(product_url("cartographic", 2025, "place", "us").endswith("/shp/cb_2025_us_place_500k.zip"))
        self.assertTrue(product_url("cartographic", 2020, "ua20", "us").endswith("ua20_corrected_500k.zip"))
        for args in [("tiger", 2025, "place", "us"), ("cartographic", 2025, "county", "../"), ("tiger",2025,"edges","11")]:
            with self.assertRaises(ValueError):
                product_url(*args)

    def test_geoids_preserve_leading_zeros_and_versioned_field_names(self):
        record = {"GEOID20":"01001020100","NAME20":"201","STATEFP20":"01"}
        self.assertEqual(fields(record)[:4],("01001020100",None,"201","01"))
        self.assertEqual(fields({"GEOID20":"22105P1/2","AFFGEOID20":"7000000US22105P1/2"})[:2],("22105P1/2","7000000US22105P1/2"))
        with self.assertRaises(ValueError):
            fields({"NAME":"Missing identifier"})

    def test_archive_size_and_projection_are_verified(self):
        with tempfile.TemporaryDirectory() as folder:
            p=Path(folder)/"shape.zip"
            with zipfile.ZipFile(p,"w") as z:
                for suffix in ["shp","shx","dbf","prj"]:
                    z.writestr("shape."+suffix,b"unsupported")
                z.writestr("../outside","unused")
            with self.assertRaisesRegex(ValueError,"NAD83"):
                unpack(p)
            with patch("import_boundaries.MAX_UNPACKED",10), self.assertRaisesRegex(ValueError,"unpacked"):
                unpack(p)


if __name__ == "__main__":
    unittest.main()
