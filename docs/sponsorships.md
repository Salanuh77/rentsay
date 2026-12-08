# Running local sponsorships

Businesses can [ask about advertising](https://rentsay.136-65-97-184.sslip.io/advertise). An inquiry records private contact details for the operator. The operator agrees the price and dates with the business, issues an invoice and confirms payment before making a placement available. Paid placement dates are inclusive UTC calendar dates. A city-specific campaign appears only on matching city and state searches. A statewide campaign can appear in that state's directory. When campaigns overlap, each matching campaign has an equal chance of filling the single sponsored slot on each search. The landlord results and review scores are calculated independently.

## Operator commands

On the Google Cloud VM, run the following from /opt/rentsay. The script reads the staff bearer token from the protected runtime configuration and sends it only to the local API proxy. The example uses placeholders for values agreed with a paying business.

```sh
sudo python3 scripts/sponsors.py inquiries
sudo python3 scripts/sponsors.py invoice --inquiry 12 --invoice REF --seller "Your billing name" --amount 100.00 --due YYYY-MM-DD --description "Agreed campaign and dates" --instructions "Your payment instructions" --out /root/REF.html
sudo python3 scripts/sponsors.py campaigns
sudo python3 scripts/sponsors.py activate --inquiry 12 --invoice REF --paid-usd 100.00 --starts YYYY-MM-DD --ends YYYY-MM-DD --state MN --city Minneapolis --name "Approved business name" --website https://example.org
sudo python3 scripts/sponsors.py stop --id 7
```

Open the private HTML invoice in a browser to print or save a PDF and deliver it to the business. The operator supplies the billing identity, price, destination and payment terms. Use an empty city for a statewide campaign. To cover multiple cities, agree how to allocate payment between placements and record each city's agreed share. The campaign listing includes the invoice reference, amount in US cents, dates and aggregate outbound visits. Visit counts measure redirect requests and can include repeated visits and automated traffic. The manual invoice amount is the agreed fixed placement price. Review names and destination websites before activation. Contact emails, invoice references and paid amounts are visible only to the authenticated operator.
