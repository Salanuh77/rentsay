package acceptance_test

import (
	"encoding/json"
	"fmt"
	"github.com/cucumber/godog"
	"net/http"
	"strings"
)

func (w *world) identitySteps(sc *godog.ScenarioContext) {
	decide := func(action string, staff bool) error {
		return w.call("POST", "/admin/identities", map[string]any{"left_id": w.maryland, "right_id": w.oregon, "action": action, "reason": "The fixture registration receipt documents this decision.", "evidence_url": "https://example.org/registration/fixture"}, staff)
	}
	linked := func() ([]map[string]any, error) {
		if e := w.call("GET", fmt.Sprintf("/landlords/%d/linked", w.maryland), nil, false); e != nil {
			return nil, e
		}
		return w.list("items")
	}
	sc.Step("^staff confirm the two profiles belong to the same company$", func() error {
		if e := decide("merge", true); e != nil {
			return e
		}
		return w.ok()
	})
	sc.Step("^the Maryland profile links to the Oregon profile$", func() error {
		rows, e := linked()
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			return fmt.Errorf("linked profiles: %v", rows)
		}
		id, _ := number(rows[0]["id"])
		if id != w.oregon {
			return fmt.Errorf("wrong linked identity %d", id)
		}
		return nil
	})
	sc.Step("^staff split the profiles after new evidence$", func() error {
		if e := decide("split", true); e != nil {
			return e
		}
		return w.ok()
	})
	sc.Step("^the Maryland profile has no linked identities$", func() error {
		rows, e := linked()
		if e != nil {
			return e
		}
		if len(rows) != 0 {
			return fmt.Errorf("unexpected linked profiles: %v", rows)
		}
		return nil
	})
	sc.Step("^I try to confirm an identity match with my tenant session$", func() error { return decide("merge", false) })
	var ownerID int64
	sc.Step("^staff approve an ownership record from a rental register$", func() error {
		caseID, ok := number(w.response["id"])
		if !ok {
			return fmt.Errorf("missing profile request ID")
		}
		data := map[string]any{"request_id": caseID, "name": "Juniper Test Partners", "kind": "LLC", "role": "owner", "property_id": w.mdProperty, "source_title": "Fixture Maryland Rental License", "source_url": "https://example.org/rental-license/fixture", "effective_from": "2020-01-01", "reason": "Reviewed the registered owner against a rental license."}
		if e := w.call("POST", "/admin/relationships", data, true); e != nil {
			return e
		}
		if e := w.expect(201); e != nil {
			return e
		}
		ownerID, ok = number(w.response["landlord_id"])
		if !ok {
			return fmt.Errorf("new owner profile absent")
		}
		return nil
	})
	sc.Step("^the reviewed owner has one property and verified source attribution$", func() error {
		if e := w.profile(ownerID); e != nil {
			return e
		}
		props, e := w.list("properties")
		if e != nil {
			return e
		}
		if len(props) != 1 {
			return fmt.Errorf("unexpected property count %d", len(props))
		}
		p := props[0]
		if w.response["name"] != "Juniper Test Partners" || p["role"] != "owner" || p["source_url"] != "https://example.org/rental-license/fixture" || p["verification"] != "verified" {
			return fmt.Errorf("missing owner attribution: %v", p)
		}
		return nil
	})
	sc.Step("^the profile case is resolved$", func() error {
		return w.count("SELECT count(*) FROM moderation_reports WHERE kind='profile' AND status='resolved'", 1)
	})
	sc.Step("^I attach redacted evidence while private storage is disabled$", func() error {
		req, e := http.NewRequestWithContext(w.ctx, "POST", fmt.Sprintf("%s/api/reviews/%d/evidence", w.server.URL, w.review), strings.NewReader("%PDF-1.7\n% Test fixture only\n%%EOF"))
		if e != nil {
			return e
		}
		req.Header.Set("Content-Type", "application/pdf")
		req.Header.Set("Origin", w.server.URL)
		res, e := w.client.Do(req)
		if e != nil {
			return e
		}
		defer res.Body.Close()
		w.status = res.StatusCode
		w.response = nil
		return json.NewDecoder(res.Body).Decode(&w.response)
	})
	sc.Step("^the review has no verification record$", func() error { return w.count("SELECT count(*) FROM verification_records", 0) })
}
