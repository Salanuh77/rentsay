import unittest
from import_parcels import FIELDS, read_rows


class StatewideAssessmentTest(unittest.TestCase):
    def test_stable_keyset_and_limited_fields(self):
        self.assertFalse({"OWNER1","OWN_ADDR","OWN_ZIP"}.intersection(FIELDS.split(",")))
        attrs = dict(OBJECTID=10,TOWN_ID=46,LOC_ID="lot",PROP_ID="tax",FY=2026,
                     USE_CODE="111",SITE_ADDR="21 Test St",CITY="Brookline",ZIP="02446",
                     YEAR_BUILT=0,BLD_AREA=15000,UNITS=8)
        def get(params):
            if "returnCountOnly" in params:
                return {"count":2}
            next_id = 10 if "OBJECTID > 0" in params["where"] else 20
            return {"features":[{"attributes":dict(attrs,OBJECTID=next_id)}]}
        self.assertEqual(read_rows(get)[0],(46,"lot","tax",2026,"111","21 Test St","Brookline","02446",None,15000,8))

    def test_failed_download_preserves_the_previous_snapshot(self):
        def incomplete(params):
            return {"count":25} if "returnCountOnly" in params else {"features":[]}
        with self.assertRaisesRegex(ValueError,"Incomplete"):
            read_rows(incomplete)
