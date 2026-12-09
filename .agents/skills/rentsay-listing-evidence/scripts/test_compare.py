import unittest
from compare import compare


class Comparison(unittest.TestCase):
    def setUp(self):
        self.host = "example.org"
        self.row = dict(state="MA", address="12 Main St", url="https://example.org/a",
                        bedrooms=0, monthly_usd_cents=165000)
        self.page = dict(items=[dict(self.row, kind="advertised", units=[self.row])],
                         total=1, next_offset=None)

    def test_changes_and_duplicates(self):
        self.assertEqual(compare([self.row], self.page, self.host)["matched"], 1)
        self.assertEqual(compare([self.row] * 2, self.page, self.host)["missing"], 1)
        other = dict(self.row, monthly_usd_cents=165001)
        self.assertEqual(compare([other], self.page, self.host), dict(matched=0, extra=1, missing=1))

    def test_rejects_extra_fields_and_incomplete_pages(self):
        for bad in (dict(self.row, contact={}), dict(self.row, url="https://example.org/a?q=1"),
                    dict(self.row, monthly_usd_cents=True)):
            with self.assertRaises(ValueError):
                compare([bad], self.page, self.host)
        with self.assertRaises(ValueError):
            compare([self.row], dict(self.page, next_offset=1), self.host)


if __name__ == "__main__":
    unittest.main()
