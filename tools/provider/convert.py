"""Convert a licensed publisher delivery to an atomic import-feed JSON Lines file."""
import argparse
import csv
import json
import os
from datetime import date
from html.parser import HTMLParser
from pathlib import Path
from tempfile import NamedTemporaryFile
from urllib.parse import urlparse


class PublisherHTML(HTMLParser):
    """Read a configured structured script or an identified publisher table."""

    def __init__(self, selector, table):
        super().__init__()
        self.selector, self.table = selector, table
        self.active = self.cell = False
        self.chunks, self.rows, self.row = [], [], []

    def handle_starttag(self, tag, attrs):
        values = dict(attrs)
        if tag == ("table" if self.table else "script") and values.get("id") == self.selector:
            self.active = True
        if self.active and self.table:
            if tag == "tr":
                self.row = []
            if tag in ("td","th"):
                self.cell, self.chunks = True, []

    def handle_endtag(self, tag):
        if not self.active:
            return
        if self.table and tag in ("td","th") and self.cell:
            self.row.append("".join(self.chunks).strip())
            self.cell = False
        if self.table and tag == "tr" and self.row:
            self.rows.append(self.row)
        if tag == ("table" if self.table else "script"):
            self.active = False

    def handle_data(self, value):
        if self.active and (self.cell or not self.table):
            self.chunks.append(value)


def value_at(row, key):
    for part in key.split("."):
        row = row[part]
    return row


def records(path, config):
    fmt = config["format"]
    if fmt == "csv":
        with path.open(encoding="utf-8-sig", newline="") as src:
            yield from csv.DictReader(src)
    elif fmt in {"json","geojson"}:
        import ijson
        with path.open("rb") as src:
            yield from ijson.items(src, config.get("items", "features.item.properties" if fmt == "geojson" else "item"))
    elif fmt == "parquet":
        from pyarrow.parquet import ParquetFile
        cols = {key.split(".")[0] for key in config["fields"].values()}
        for batch in ParquetFile(path).iter_batches(batch_size=1024, columns=sorted(cols)):
            yield from batch.to_pylist()
    elif fmt in {"jsonld","embedded-json","html-table"}:
        if path.stat().st_size > 8_000_000:
            raise ValueError("Publisher HTML exceeds the 8 MB per-page limit")
        doc = PublisherHTML(config["element_id"], fmt == "html-table")
        doc.feed(path.read_text(encoding="utf-8"))
        if doc.table:
            header,*table_rows = doc.rows
            for row in table_rows:
                yield dict(zip(header,row,strict=True))
        else:
            data = json.loads("".join(doc.chunks))
            if config.get("items"):
                data = value_at(data, config["items"])
            for row in data if isinstance(data,list) else [data]:
                if fmt != "jsonld" or row.get("@type") == config["entity_type"]:
                    yield row
    else:
        raise ValueError(f"Unsupported delivery format {fmt}")


def convert(source, target, config):
    fields = config["fields"]
    kind = config["type"]
    allowed = {"id","property","date","description","url"}
    required = {"id","property","date"} | ({"url"} if kind == "listing" else {"description"} if kind == "violation" else set())
    if (kind not in {"listing","violation","registration"} or not required <= fields.keys() <= allowed
        or urlparse(config["rights_url"]).scheme != "https"):
        raise ValueError("Supply permitted field mappings, a supported record type and the publisher's rights URL")
    tmp = None
    try:
        with NamedTemporaryFile(mode="w", dir=target.parent, encoding="utf-8", delete=False) as out:
            tmp = Path(out.name)
            count = 0
            for row in records(source,config):
                projected = {dest: value_at(row, key) for dest,key in fields.items()}
                if any(projected[k] is None or str(projected[k]).strip() == "" for k in required):
                    raise ValueError("Source is missing a required field")
                entry = {k:str(v) for k,v in projected.items() if v is not None}
                date.fromisoformat(entry["date"])
                out.write(json.dumps({"type":kind, **entry},ensure_ascii=False)+"\n")
                count += 1
            if count == 0:
                raise ValueError("No eligible rows in delivery")
        os.replace(tmp,target)
        return count
    finally:
        if tmp:
            tmp.unlink(missing_ok=True)


if __name__ == "__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    for arg in ("manifest","source","target"):
        parser.add_argument(arg,type=Path)
    args=parser.parse_args()
    print(convert(args.source,args.target,json.loads(args.manifest.read_text(encoding="utf-8"))),"rows")
