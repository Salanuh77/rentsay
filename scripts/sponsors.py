"""Manage manually invoiced RentSay sponsorships from the pilot VM."""
import argparse
from decimal import Decimal, InvalidOperation
from datetime import date
from html import escape
import json
import os
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen


def amount_cents(raw):
    try:
        cents = Decimal(raw) * 100
        if not cents.is_finite() or not (0 < cents <= 2147483647) or cents != cents.to_integral_value():
            raise ValueError()
        return int(cents)
    except (ValueError, InvalidOperation):
        raise argparse.ArgumentTypeError("Enter a positive USD amount with at most two decimal places.") from None


def invoice_html(lead, args):
    area = ", ".join(filter(None, (lead["city"], lead["state"])))
    return f"""<!doctype html><html lang="en"><meta charset="utf-8">
<title>Invoice {escape(args.invoice)}</title>
<style>body{{max-width:42rem;margin:4rem auto;font:16px/1.55 system-ui;color:#202235}}
header{{border-bottom:2px solid #202235}}section{{margin:2rem 0}}h1,h2{{line-height:1.1}}
@media print{{body{{margin:1.5cm}}}}</style>
<header><p>{escape(args.seller)}</p><h1>Invoice {escape(args.invoice)}</h1></header>
<section><strong>Bill to</strong><p>{escape(lead["business_name"])}<br>{escape(lead["email"])}</p></section>
<section><h2>RentSay advertising</h2><p>{escape(args.description)}</p>
<p>Requested market · {escape(area)}</p><p>Issued {date.today().isoformat()} · Due {args.due.isoformat()}</p>
<p><strong>Total due · USD {Decimal(args.amount) / 100:,.2f}</strong></p></section>
<section><strong>Payment instructions</strong><p style="white-space:pre-wrap">{escape(args.instructions)}</p></section></html>"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("inquiries")
    commands.add_parser("campaigns")
    invoice = commands.add_parser("invoice", help="Create a printable HTML invoice. Delivery is manual.")
    invoice.add_argument("--inquiry", required=True, type=int)
    for field in ("invoice", "seller", "instructions", "description"):
        invoice.add_argument("--" + field, required=True)
    invoice.add_argument("--amount", required=True, type=amount_cents, metavar="USD")
    invoice.add_argument("--due", required=True, type=date.fromisoformat)
    invoice.add_argument("--out", required=True, type=Path)
    stop = commands.add_parser("stop")
    stop.add_argument("--id", required=True, type=int)
    activate = commands.add_parser("activate")
    activate.add_argument("--inquiry", required=True, type=int)
    for arg in ("invoice", "starts", "ends", "state", "name", "website"):
        activate.add_argument("--" + arg, required=True)
    activate.add_argument("--paid-usd", required=True, type=amount_cents)
    activate.add_argument("--city", default="")
    args = parser.parse_args()
    token = os.environ.get("MODERATOR_TOKEN")
    if not token:
        settings = Path("/srv/rentsay/data/runtime.env").read_text().splitlines()
        token = next(v.split("=", 1)[1] for v in settings if v.startswith("MODERATOR_TOKEN="))
    base = "http://127.0.0.1:3000/api/admin/"
    path = "sponsorship-inquiries" if args.action == "inquiries" else "sponsorships"
    method, body = "GET", None
    if args.action == "stop":
        path += "/" + str(args.id)
        method = "DELETE"
    if args.action == "activate":
        method = "POST"
        body = json.dumps(dict(inquiry_id=args.inquiry, business_name=args.name, website=args.website,
                               starts_on=args.starts, ends_on=args.ends, invoice_ref=args.invoice,
                               city=args.city, state=args.state.upper(), paid_cents=args.paid_usd)).encode()
    if args.action == "invoice":
        path = "sponsorship-inquiries/" + str(args.inquiry)
    request = Request(base + path, data=body, method=method, headers={
        "Authorization": "Bearer " + token, "Content-Type": "application/json"})
    try:
        with urlopen(request, timeout=20) as response:
            data = json.load(response)
        if args.action == "invoice":
            with args.out.open("x", encoding="utf8", opener=lambda p, flags: os.open(p, flags, 0o600)) as handle:
                handle.write(invoice_html(data, args))
            print("Created", args.out)
        else:
            print(json.dumps(data, indent=2))
    except HTTPError as exc:
        raise SystemExit("Request failed (%d): %s" % (exc.code, exc.read().decode())) from exc


if __name__ == "__main__":
    main()
