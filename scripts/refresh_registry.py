"""Refresh state-level coverage from publisher statistics. Counts describe source rows."""
import datetime
import json
import pathlib
import urllib.parse
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[1] / "registry"
STATES = "AL AK AZ AR CA CO CT DE FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY".split()


def fetch(url, **params):
    url += "?" + urllib.parse.urlencode({"f": "json", **params})
    with urllib.request.urlopen(url, timeout=90) as response:
        result = json.load(response)
    if "error" in result:
        raise ValueError(result["error"])
    return result


def refresh(feed):
    layer = fetch(feed["url"])
    required = {"OBJECTID", feed["external"], *feed["fields"].values()}
    required.update(filter(None, [feed["entity"], feed["identifier"]]))
    missing = required.difference(field["name"] for field in layer["fields"])
    if missing:
        raise ValueError(f"Missing fields for {feed['id']}: {missing}")
    item = layer["serviceItemId"]
    metadata = fetch(f"https://www.arcgis.com/sharing/rest/content/items/{item}")
    if feed.get("scope"):
        scopes = [feed["scope"]]
        counts = {scopes[0]: fetch(feed["url"] + "/query", where=feed["filter"], returnCountOnly="true")["count"]}
    else:
        scopes = STATES
        result = fetch(feed["url"] + "/query", where=feed["filter"],
                       groupByFieldsForStatistics="STD_ST", returnGeometry="false",
                       outStatistics=json.dumps([{"statisticType": "count", "onStatisticField": "OBJECTID", "outStatisticFieldName": "records"}]))
        if result.get("exceededTransferLimit"):
            raise ValueError("Incomplete coverage summary")
        counts = {str(r["attributes"]["STD_ST"]).strip(): r["attributes"]["records"] for r in result["features"]}
    for state in scopes:
        path = ROOT / "states" / state / (feed["id"] + ".json")
        path.parent.mkdir(parents=True, exist_ok=True)
        obj = dict(state=state, feed=feed["id"], publisher_item=f"https://www.arcgis.com/home/item.html?id={item}",
                   publisher_modified=datetime.datetime.fromtimestamp(metadata["modified"]/1000, datetime.timezone.utc).isoformat(),
                   checked=datetime.date.today().isoformat(), upstream_records=counts.get(state, 0),
                   where=feed["filter"] if feed.get("scope") else f"STD_ST='{state}' AND ({feed['filter']})", enabled=counts.get(state, 0) > 0)
        path.write_text(json.dumps(obj, indent=2) + "\n", encoding="utf8")


if __name__ == "__main__":
    for entry in json.loads((ROOT / "feeds.json").read_text()):
        refresh(entry)
