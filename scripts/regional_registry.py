"""Verify government address/parcel discovery sources using a pinned OpenAddresses checkout.

Usage: python scripts/regional_registry.py /path/to/openaddresses [--states MD NY] [--discover]
A normal refresh rechecks the selected source. --discover permits choosing a replacement.
"""
import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import date
from html import unescape
import json
from pathlib import Path
import re
import subprocess
import threading
from urllib.parse import urlencode, urlparse, urlunparse
from urllib.request import Request, urlopen

REV = "08f2201b00b24894417d7b6c276f8e2c49a8d70a"
STATES = "AL AK AZ AR CA CO CT DE FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY".split()
OUT = Path(__file__).resolve().parents[1] / "registry" / "regional"
ARCGIS = re.compile(r"^services[0-9]*\.arcgis\.com$")
CIVIC = re.compile(r"county|borough|parish|city of|municipal|state of|department|government|regional|gis council|commonwealth|commission|council|authority|university|district|town of|massgis|geospatial|public safety", re.I)
HOST_SLOTS = {}
LOCK = threading.Lock()
WV_PORTAL = "https://www.mapwv.gov/property/"
RI_PORTAL = "https://www.edc.uri.edu/"


def host_of(url):
    return (urlparse(url).hostname or "").lower()


def govt_host(host):
    return host.endswith((".gov", ".gov.us")) or bool(re.search(r"\.[a-z]{2}\.us$", host))


def url_for(url, **params):
    parsed = urlparse(url)
    return urlunparse(parsed._replace(query=urlencode(params)))


def fetch(url, *, binary=False):
    host = host_of(url)
    with LOCK:
        slot = HOST_SLOTS.setdefault(host, threading.BoundedSemaphore(2))
    headers = {"User-Agent": "LandlordAtlas/1.0 source-metadata verification"}
    if binary:
        headers["Range"] = "bytes=0-3"
    with slot, urlopen(Request(url, headers=headers), timeout=9) as response:
        if binary:
            if response.read(4) != b"PK\x03\x04":
                raise ValueError("archive signature mismatch")
            return {"checked_url": response.geturl(), "http_status": response.status}
        body = response.read(2_000_001)
    if len(body) > 2_000_000:
        raise ValueError("metadata exceeds bound")
    data = json.loads(body)
    if "error" in data:
        raise ValueError(str(data["error"])[:100])
    return data


def plain(text):
    return " ".join(unescape(re.sub(r"<[^>]+>", " ", text or "")).split())


def candidates(repo, state):
    entries = []
    for path in sorted((repo / "sources" / "us" / state.lower()).glob("*.json")):
        data = json.loads(path.read_text(encoding="utf8"))
        for kind in ("parcels", "addresses"):
            for layer in data.get("layers", {}).get(kind, []):
                url = layer.get("data", "")
                if not isinstance(url, str) or not url.startswith("https://"):
                    continue
                host = host_of(url)
                esri = layer.get("protocol", "").lower() == "esri"
                archive = layer.get("compression") == "zip" and govt_host(host)
                if "firstmaptest" in host:
                    continue
                university_source = state == "WV" and host == "services.wvgis.wvu.edu"
                if not ((esri and (govt_host(host) or ARCGIS.match(host) or university_source)) or archive):
                    continue
                if path.stem == "statewide" and layer.get("name") not in ("state","statewide"):
                    continue
                # DeSoto's direct county GIS organization publishes both data types.
                if state == "MS" and path.stem != "desoto":
                    continue
                sort = (kind != "parcels", path.stem != "statewide", not esri,
                        not govt_host(host), not bool(layer.get("license")), path.name, layer.get("name",""))
                entries.append((sort, path.relative_to(repo).as_posix(), data.get("coverage", {}), kind, layer))
    return sorted(entries, key=lambda entry: entry[0])


def direct_fields(conform, fields):
    """Project only useful identifiers and rental-location components with published field names."""
    lookup = {name.lower(): name for name in fields}
    mapping = {}
    for key in ("pid", "number", "street", "city", "district", "region", "postcode"):
        source = conform.get(key)
        parts = [source] if isinstance(source, str) else source
        if isinstance(parts, list) and parts and all(isinstance(p, str) and p.lower() in lookup for p in parts):
            names = [lookup[p.lower()] for p in parts]
            mapping[key] = names[0] if isinstance(source, str) else names
        elif isinstance(source, dict) and isinstance(source.get("field"), str) and source["field"].lower() in lookup:
            mapping[key] = {**source, "field": lookup[source["field"].lower()]}
    return mapping


def inspect(repo, state, entry):
    _, path, coverage, kind, layer = entry
    url = layer["data"].rstrip("/")
    host = host_of(url)
    if urlparse(url).query or urlparse(url).username:
        raise ValueError("expect publisher URL without credentials or query")
    layer_name = layer.get("name", "")
    origin = f"https://github.com/openaddresses/openaddresses/blob/{REV}/{path}"
    restrictions = {"clearance": "pending publisher terms review", "catalog_license": layer.get("license"),
                    "terms_url": (layer.get("license", {}).get("url") if isinstance(layer.get("license"), dict) else None)}
    label = {k: v for k, v in coverage.items() if k in {"US Census","city","county","state","country"}}
    result = {"state": state, "catalog_coverage": label, "catalog_area": Path(path).stem, "catalog_layer": layer_name,
              "catalog_path": path, "catalog_evidence": origin, "layer_type": kind, "endpoint": url,
              "ingestion_status": "discovery-only", "intended_use": "parcel matching" if kind=="parcels" else "address geocoding only",
              "publisher_update_frequency": "unknown", "reuse": restrictions, "checked": date.today().isoformat()}
    conform = layer.get("conform", {})
    if layer.get("protocol","").lower() != "esri":
        check = fetch(url, binary=True)
        mapping = {k:v for k,v in conform.items() if k in {"pid","number","street","city","region","postcode"}}
        if not mapping or host_of(check["checked_url"]) != host:
            raise ValueError("unverified archive")
        result.update(format=f"ZIP / {conform.get('format','unspecified')}", publisher_evidence=url,
                      publisher_host=host, field_mapping=mapping, mapping_evidence="OpenAddresses catalog",
                      validation="Publisher returned ZIP signature; catalog mapping is unverified.", title=Path(urlparse(url).path).stem)
        return result
    if not re.search(r"/(?:Map|Feature)Server/\d+$",url,re.I):
        raise ValueError("expected layer URL")
    metadata_url = url_for(url, f="json")
    metadata = fetch(metadata_url)
    fields = [f["name"] for f in metadata.get("fields", [])]
    if not fields or "Query" not in metadata.get("capabilities",""):
        raise ValueError("layer unavailable for queries")
    mapping = direct_fields(conform, fields)
    if (kind == "parcels" and "pid" not in mapping) or (kind=="addresses" and "street" not in mapping and "number" not in mapping):
        raise ValueError("catalog mapping incompatible with current layer")
    result.update(title=metadata.get("name"), format="ArcGIS REST JSON", publisher_host=host, field_mapping=mapping,
                  mapping_evidence="Publisher layer fields checked against OpenAddresses",
                  metadata_url=metadata_url, geometry_type=metadata.get("geometryType"),
                  publisher_credit=plain(metadata.get("copyrightText")) or None, publisher_evidence=metadata_url)
    if host == "services.wvgis.wvu.edu" and state == "WV":
        result.update(publisher_organization="WV GIS Technical Center and WV Property Tax Division",
                      publisher_evidence=WV_PORTAL, publisher_update_frequency="yearly",
                      frequency_evidence=WV_PORTAL)
    if ARCGIS.match(host):
        match = re.match(r"^/([^/]+)/arcgis/rest/",urlparse(url).path,re.I)
        if not match: raise ValueError("missing ArcGIS organization ID")
        org_url = f"https://www.arcgis.com/sharing/rest/portals/{match.group(1)}?f=json"
        org = fetch(org_url)
        name = org.get("name", "")
        official_url = org.get("urlKey", "")
        uri_edc = state == "RI" and match.group(1) == "S8zZg9pg23JUEexQ" and name == "Environmental Data Center"
        if not uri_edc and not CIVIC.search(name) and not govt_host(host_of(layer.get("website", ""))):
            raise ValueError("no civic publisher attribution")
        result.update(publisher_organization=name, publisher_evidence=org_url, publisher_portal_key=official_url)
        if uri_edc:
            result["publisher_affiliation_evidence"] = RI_PORTAL
    count_url = url_for(url+"/query",f="json",where="1=1",returnCountOnly="true")
    count = fetch(count_url).get("count")
    if not isinstance(count,int) or count < 1:
        raise ValueError("empty or invalid publisher count")
    result.update(count_evidence=count_url, upstream_rows=count,
                  validation="Public layer metadata, field mapping and positive count verified.")
    item = metadata.get("serviceItemId")
    if item:
        item_url = f"https://www.arcgis.com/sharing/rest/content/items/{item}?f=json"
        try:
            detail = fetch(item_url)
        except (OSError,ValueError):
            detail = {}
        if detail.get("id")==item:
            result["publisher_item"] = f"https://www.arcgis.com/home/item.html?id={item}"
            restrictions["publisher_terms_present"] = bool(plain(detail.get("licenseInfo")))
            if restrictions["publisher_terms_present"]:
                restrictions["terms_url"] = result["publisher_item"]
                restrictions["terms_excerpt"] = " ".join(plain(detail["licenseInfo"]).split()[:18])
            frequency = detail.get("updateFrequency")
            if frequency: result["publisher_update_frequency"] = frequency
    return result


def update(repo, state, discover):
    path = OUT / "states" / f"{state}.json"
    previous = json.loads(path.read_text(encoding="utf8")) if path.exists() else None
    entries = candidates(repo,state)
    if previous and not discover:
        entries = [entry for entry in entries if entry[1]==previous["catalog_path"] and entry[4]["data"].rstrip("/")==previous["endpoint"]]
    errors=[]
    for entry in entries:
        try:
            result = inspect(repo,state,entry)
        except (OSError,ValueError,KeyError) as exc:
            errors.append(f"{entry[1]}: {str(exc)[:120]}")
            continue
        path.parent.mkdir(parents=True,exist_ok=True)
        path.write_text(json.dumps(result, indent=2, ensure_ascii=False)+"\n",encoding="utf8")
        return f"{state} {entry[3]} {result['title']} ({host_of(result['endpoint'])})"
    raise RuntimeError(f"{state}: no verified source. " + " | ".join(errors[:8]))


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("checkout",type=Path)
    parser.add_argument("--states",nargs="+",choices=STATES,default=STATES)
    parser.add_argument("--discover",action="store_true")
    args=parser.parse_args()
    rev=subprocess.check_output(["git","-C",str(args.checkout),"rev-parse","HEAD"],text=True).strip()
    if rev!=REV: parser.error(f"check out {REV} before regenerating")
    failed=[]
    with ThreadPoolExecutor(max_workers=8) as pool:
        jobs={s:pool.submit(update,args.checkout,s,args.discover) for s in args.states}
        for s,future in jobs.items():
            try: print(future.result(),flush=True)
            except RuntimeError as exc: failed.append(str(exc))
    if failed: raise SystemExit("\n".join(failed))


if __name__=="__main__":
    main()
