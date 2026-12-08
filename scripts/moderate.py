"""Inspect moderation queues or explicitly decide one item using the staff API."""
import argparse
import json
import os
import sys
from urllib.error import HTTPError
from urllib.parse import urlparse
from urllib.request import Request, urlopen


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--origin", default=os.getenv("PUBLIC_ORIGIN") or "http://localhost:3000")
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("list")
    decide = commands.add_parser("decide")
    decide.add_argument("resource", choices=["reviews", "responses", "requests", "submissions"])
    decide.add_argument("id", type=int)
    decide.add_argument("status", choices=["published", "rejected", "approved", "resolved", "declined"])
    decide.add_argument("--reason", required=True)
    args = parser.parse_args()
    origin = urlparse(args.origin)
    if origin.path not in ("","/") or origin.query or origin.fragment or origin.username:
        parser.error("Supply a site origin.")
    if origin.scheme != "https" and not (origin.scheme == "http" and origin.hostname in ("localhost","127.0.0.1","::1")):
        parser.error("Staff API access requires HTTPS or loopback HTTP.")
    token = os.environ.get("MODERATOR_TOKEN")
    if not token:
        parser.error("Set MODERATOR_TOKEN in this process.")
    def request(path, body=None):
        req = Request(args.origin.rstrip("/") + "/api/admin/" + path,
                      data=json.dumps(body).encode() if body else None, method="PATCH" if body else "GET",
                      headers={"Authorization":"Bearer "+token,"Content-Type":"application/json"})
        with urlopen(req,timeout=20) as response:
            return json.load(response)
    try:
        if args.command == "list":
            result = {"moderation": request("queue"), "submissions": request("submissions")}
        else:
            if args.id <= 0:
                parser.error("Choose a positive item ID.")
            result = request(f"{args.resource}/{args.id}", {"status": args.status, "reason": args.reason})
        print(json.dumps(result,indent=2))
    except HTTPError as error:
        print(f"HTTP {error.code}: {error.read(2000).decode(errors='replace')}",file=sys.stderr)
        raise SystemExit(1)


if __name__ == "__main__":
    main()
