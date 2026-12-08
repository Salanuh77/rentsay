"""Verify Wikimedia apartment photo collections for cities in the rental directory.

Requires Python 3, requests, psql on PATH, and DATABASE_URL. Run from the repo root.
The output contains catalog and geography metadata only. No images are retrieved.
"""
import argparse
from collections import defaultdict
from datetime import date
import json
import os
from pathlib import Path
import re
import subprocess
import time

import requests

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "internal" / "propertyphotos" / "cities.json"
COMMONS = "https://commons.wikimedia.org/w/api.php"
AGENT = "RentSay/1.0 (https://github.com/Salanuh77/landlord-atlas; rental catalog discovery)"
CITY_QUERY = """
WITH cities AS (
 SELECT p.state,p.city,count(DISTINCT p.id) AS total FROM properties p
 JOIN source_records r ON r.property_id=p.id JOIN sources s ON s.id=r.source_id
 WHERE s.feed IN ('assisted-multifamily','insured-multifamily','public-buildings','tax-credit','minneapolis-licenses')
 AND p.city ~ '^[A-Za-z][A-Za-z .-]{1,50}$' GROUP BY p.state,p.city
), ranked AS (
 SELECT *,row_number() OVER(PARTITION BY state ORDER BY total DESC,city) AS rank FROM cities
) SELECT json_agg(json_build_object('city',city,'state',state) ORDER BY state,rank)
 FROM ranked WHERE rank<=12 AND total>=5
"""
EXTRA = {
    ("MN", "Minneapolis"): ["High-rise apartment buildings in Minneapolis", "Public housing in Minneapolis",
                            "Residential buildings in Minneapolis", "Houses in Minneapolis"],
}
CITY_ALIASES = {"New York": "New York City", "Saint Louis": "St. Louis", "Saint Paul": "Saint Paul"}


def registry(cities, states, kinds):
    options = defaultdict(set)
    for row in cities:
        city, code = row["city"], row["state"]
        state = states[code]
        labels = {city, CITY_ALIASES.get(city, city)}
        if city.startswith("Saint "):
            labels.add("St. " + city[6:])
        for label in labels:
            for area in (label, f"{label}, {state}"):
                for kind in kinds:
                    options[kind + " in " + area].add((code, city))
        for extra in EXTRA.get((code, city), []):
            options[extra].add((code, city))

    found = defaultdict(list)
    titles = sorted(options)
    session = requests.Session()
    session.headers["User-Agent"] = AGENT
    for start in range(0, len(titles), 35):
        batch = titles[start:start + 35]
        params = {"action": "query", "format": "json", "formatversion": 2,
                  "prop": "categoryinfo|categories", "cllimit": 500, "maxlag": 5,
                  "titles": "|".join("Category:" + title for title in batch)}
        response = session.get(COMMONS, params=params, timeout=45)
        response.raise_for_status()
        data = response.json()
        if data.get("error") or data.get("continue"):
            raise RuntimeError("Incomplete Commons geographic catalog lookup")
        for page in data["query"]["pages"]:
            category = page["title"].removeprefix("Category:")
            file_count = page.get("categoryinfo", {}).get("files", 0)
            if not file_count or category not in options:
                continue
            parents = [c["title"].removeprefix("Category:") for c in page.get("categories", [])]
            for code, city in options[category]:
                # A same-named city elsewhere must not qualify. Require a confirmed state
                # in the category name or in a geographically relevant parent category.
                state = re.escape(states[code])
                state_match = re.compile(r"(?<![\w])" + state + r"(?![\w])", re.I)
                geo = next((p for p in sorted(parents) if state_match.search(p)
                            and any(word in p.lower() for word in (" in ", " of ", " by "))), "")
                if state_match.search(category) or geo or category in EXTRA.get((code, city), []):
                    found[code,city].append({"title": category, "files_at_check": file_count,
                                             "geography_evidence": geo or category})
        time.sleep(1)
    return [{"state": code, "city": city, "categories": sorted(categories, key=lambda x: x["title"])}
            for (code, city), categories in sorted(found.items())]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cities", type=Path, help="Existing JSON city/state inventory instead of PostgreSQL")
    args = parser.parse_args()
    if args.cities:
        cities = json.loads(args.cities.read_text())
    else:
        # libpq consumes the connection string via the environment, keeping it off argv.
        env = {**os.environ, "PGDATABASE": os.environ["DATABASE_URL"]}
        output = subprocess.check_output(["psql", "-At", "-c", CITY_QUERY], env=env, text=True)
        cities = json.loads(output)
    state_file = (ROOT / "web" / "lib" / "states.mjs").read_text()
    states = dict(re.findall(r'\["\d+", "([A-Z]{2})", "([^"]+)"\]', state_file))
    registrations = registry(cities, states, ["Apartment buildings"])
    covered = {row["state"] for row in registrations}
    remaining = [row for row in cities if row["state"] not in covered]
    registrations.extend(registry(remaining, states, ["Residential buildings", "Public housing"]))
    covered = {row["state"] for row in registrations}
    registrations.extend(statewide_catalogs(states, covered))
    registrations.sort(key=lambda row: (row["state"], row["city"]))
    if not registrations:
        raise RuntimeError("No verified city collections")
    payload = {"checked": date.today().isoformat(), "cities": registrations}
    OUTPUT.write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")
    count = sum(bool(row["city"]) for row in registrations)
    print(f"{count} city registrations and {len(registrations)-count} statewide registrations "
          f"across {len(set(r['state'] for r in registrations))} states")


def statewide_catalogs(states, covered):
    # Some states have no dedicated city-level apartment category with files.
    # Their statewide apartment collections still supply exact city/address captions.
    choices = {}
    for code, state in states.items():
        if code not in covered:
            for subject in ("Apartment buildings in ", "Apartment buildings on the National Register of Historic Places in "):
                choices[subject + state] = (code, state)
    if not choices:
        return []
    pages = []
    labels = sorted(choices)
    for start in range(0, len(labels), 35):
        q = {"action": "query", "format": "json", "formatversion": 2, "prop": "categoryinfo",
             "titles": "|".join("Category:" + c for c in labels[start:start+35]), "maxlag": 5}
        response = requests.get(COMMONS, params=q, headers={"User-Agent": AGENT}, timeout=45)
        response.raise_for_status()
        pages.extend(response.json()["query"]["pages"])
        time.sleep(1)
    scoped = defaultdict(list)
    for page in pages:
        title = page["title"].removeprefix("Category:")
        count = page.get("categoryinfo", {}).get("files", 0)
        if count:
            code, state = choices[title]
            scoped[code, state].append({"title": title, "files_at_check": count, "geography_evidence": title})
    return [{"state": code, "state_name": state, "city": "",
             "categories": sorted(categories, key=lambda x: x["title"])}
            for (code, state), categories in sorted(scoped.items())]


if __name__ == "__main__":
    main()
