"""Discover further county and city sources. Write separate provenance records for human review."""
import argparse
import concurrent.futures
import hashlib
import itertools
import json
from pathlib import Path
import subprocess
from regional_registry import REV, STATES, OUT, candidates, inspect


def discover(repo, dest, target):
    if subprocess.check_output(["git", "-C", str(repo), "rev-parse", "HEAD"], text=True).strip() != REV:
        raise ValueError("Use the pinned OpenAddresses revision from regional_registry.py")
    known = {json.loads(p.read_text(encoding="utf8"))["endpoint"] for p in (OUT / "states").glob("*.json")}
    per_state = []
    for state in STATES:
        entries = []
        jurisdictions = set()
        for item in candidates(repo, state):
            _, path, _, _, layer = item
            url = layer["data"].rstrip("/")
            if url in known or path in jurisdictions or path.endswith("/statewide.json"):
                continue
            known.add(url)
            jurisdictions.add(path)
            entries.append((state, item))
        per_state.append(entries)
    # Cover states in rotation so a large statewide catalog cannot dominate selection.
    queue = (x for round_ in itertools.zip_longest(*per_state) for x in round_ if x is not None)
    def run(pair):
        state, item = pair
        try:
            record = inspect(repo,state,item)
            return state,record
        except (OSError,ValueError,KeyError):
            return state,None
    accepted = 0
    with concurrent.futures.ThreadPoolExecutor(max_workers=12) as executor:
        while accepted < target:
            block = list(itertools.islice(queue, min(24, max(4,target-accepted))))
            if not block:
                break
            for state, record in executor.map(run,block):
                if record is None or accepted >= target:
                    continue
                slug = Path(record["catalog_path"]).stem
                key = hashlib.sha256(record["endpoint"].encode()).hexdigest()[:8]
                path = dest / state / f"{slug}-{key}.json"
                path.parent.mkdir(parents=True,exist_ok=True)
                path.write_text(json.dumps(record,indent=2,ensure_ascii=False)+"\n",encoding="utf8")
                accepted += 1
    return accepted


if __name__ == "__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("checkout",type=Path)
    cli.add_argument("--output",type=Path,default=OUT/"local")
    cli.add_argument("--limit",type=int,default=200)
    args=cli.parse_args()
    print(f"Recorded {discover(args.checkout,args.output,args.limit)} independently checked sources.")
