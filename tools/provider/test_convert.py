import json
import tempfile
import unittest
from pathlib import Path

from convert import convert


class PublisherFormatTest(unittest.TestCase):
    def test_equivalent_licensed_files(self):
        import pyarrow as pa
        import pyarrow.parquet as pq

        row = {"identifier":"01", "site":"rental:42", "expiry":"2027-01-31", "private":"discard"}
        config = {"fields":{"id":"identifier","property":"site","date":"expiry"},
                  "type":"registration","rights_url":"https://publisher.example/rights"}
        table = "<table id='feed'><tr><th>identifier</th><th>site</th><th>expiry</th></tr><tr><td>01</td><td>rental:42</td><td>2027-01-31</td></tr></table>"
        with tempfile.TemporaryDirectory() as directory:
            source, target = Path(directory)/"source", Path(directory)/"selected"
            for fmt,content in [
                ("csv","identifier,site,expiry,private\n01,rental:42,2027-01-31,discard\n"),
                ("parquet",None),("html-table",table),("json",json.dumps([row])),
                ("geojson",json.dumps({"type":"FeatureCollection","features":[{"properties":row}]})),
                ("jsonld",f'<script id="feed" type="application/ld+json">{json.dumps(dict(row, **{"@type":"Place"}))}</script>'),
                ("embedded-json",f'<script id="feed" type="application/json">{json.dumps([row])}</script>'),
            ]:
                with self.subTest(fmt=fmt):
                    if content is None:
                        pq.write_table(pa.Table.from_pylist([row]),source)
                    else:
                        source.write_text(content,encoding="utf-8")
                    self.assertEqual(convert(source,target,dict(config, format=fmt, element_id="feed",entity_type="Place")),1)
                    self.assertEqual(json.loads(target.read_text()), {"id":"01","property":"rental:42","date":"2027-01-31","type":"registration"})
            source.write_text(json.dumps([row,{"site":"broken"}]))
            previous = target.read_bytes()
            with self.assertRaises(KeyError):
                convert(source,target,dict(config,format="json"))
            self.assertEqual(target.read_bytes(),previous)
