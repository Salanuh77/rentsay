"""Compare approved public facts offline. Never log individual rows."""
import json
import sys
from collections import Counter
from pathlib import Path
from urllib.parse import urlsplit


def key(row, host):
    if set(row) != {"state", "address", "url", "bedrooms", "monthly_usd_cents"}:
        raise ValueError
    u = urlsplit(row["url"])
    if u.scheme != "https" or u.netloc != host or u.query or u.fragment or u.username is not None:
        raise ValueError
    address = " ".join(row["address"].split()).casefold()
    if not address or row["state"] not in ("MA", "NY"):
        raise ValueError
    for field in ("bedrooms", "monthly_usd_cents"):
        n = row[field]
        if n is not None and (type(n) is not int or n < 0):
            raise ValueError
    return row["state"], address, row["url"], row["bedrooms"], row["monthly_usd_cents"]


def compare(sample, page, host):
    if not sample or not host or page["next_offset"] is not None or page["total"] != len(page["items"]):
        raise ValueError
    expected = Counter(key(row, host) for row in sample)
    if len({row[0] for row in expected}) != 1:
        raise ValueError
    actual = Counter()
    for item in page["items"]:
        if item["kind"] != "advertised" or item["state"] != sample[0]["state"]:
            raise ValueError
        if urlsplit(item["url"]).netloc != host:
            continue
        for unit in item["units"]:
            row = {k: item[k] for k in ("url", "address", "state")}
            row.update({k: unit.get(k) for k in ("bedrooms", "monthly_usd_cents")})
            actual[key(row, host)] += 1
    return dict(matched=sum((expected & actual).values()), missing=sum((expected - actual).values()),
                extra=sum((actual - expected).values()))


if __name__ == "__main__":
    try:
        _, sample_path, page_path, domain = sys.argv
        result = compare(json.loads(Path(sample_path).read_text(encoding="utf-8-sig")),
                         json.loads(Path(page_path).read_text(encoding="utf-8-sig")), domain)
    except (ValueError, OSError, AttributeError, TypeError, KeyError):
        sys.exit("Use approved facts and a complete single-state directory.")
    print(json.dumps(result))
    sys.exit(int(bool(result["missing"] or result["extra"])))
