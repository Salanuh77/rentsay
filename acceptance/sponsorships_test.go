package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
	"time"
)

func (w *world) sponsorshipSteps(sc *godog.ScenarioContext) {
	var campaignID int64
	sc.Step("^a business requests advertising in Baltimore$", func() error {
		if e := w.call("POST", "/sponsorship-inquiries", map[string]string{"business_name": "Fixture Local Services", "email": "business@example.org", "city": "Baltimore", "state": "MD"}, false); e != nil {
			return e
		}
		return w.expect(201)
	})
	sc.Step("^(Baltimore|Annapolis) has ([0-9]+) sponsored placements?$", func(city string, want int) error {
		if e := w.call("GET", "/sponsorships?state=MD&city="+city, nil, false); e != nil {
			return e
		}
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		if len(rows) != want {
			return fmt.Errorf("found %d placements in %s", len(rows), city)
		}
		for _, row := range rows {
			if row["email"] != nil || row["invoice_ref"] != nil || row["business_name"] != "Fixture Local Services" {
				return fmt.Errorf("incorrect public sponsorship projection")
			}
		}
		return nil
	})
	sc.Step("^staff records the paid invoice for Baltimore$", func() error {
		if e := w.call("GET", "/admin/sponsorship-inquiries", nil, true); e != nil {
			return e
		}
		leads, e := w.list("items")
		if e != nil {
			return e
		}
		if len(leads) != 1 {
			return fmt.Errorf("expected one private inquiry")
		}
		today := time.Now().UTC().Format(time.DateOnly)
		offer := map[string]any{"inquiry_id": leads[0]["id"], "business_name": "Fixture Local Services", "website": "https://example.org/offer", "state": "MD", "city": "Baltimore", "invoice_ref": "INV-001", "paid_cents": 10000, "starts_on": today, "ends_on": today}
		if e := w.call("POST", "/admin/sponsorships", offer, true); e != nil {
			return e
		}
		if e := w.expect(201); e != nil {
			return e
		}
		campaignID, _ = number(w.response["id"])
		return nil
	})
	sc.Step("^the sponsorship leaves the landlord directory empty$", func() error {
		if e := w.call("GET", "/landlords", nil, false); e != nil {
			return e
		}
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		if len(rows) != 0 {
			return fmt.Errorf("advertiser entered organic results")
		}
		return nil
	})
	sc.Step("^staff stops the placement$", func() error {
		return w.call("DELETE", fmt.Sprintf("/admin/sponsorships/%d", campaignID), map[string]string{}, true)
	})
	sc.Step("^a visitor requests the advertising inbox$", func() error { return w.call("GET", "/admin/sponsorship-inquiries", nil, false) })
}
