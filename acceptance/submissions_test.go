package acceptance_test

import (
	"fmt"
	"net/url"

	"github.com/cucumber/godog"
)

const proposedLandlord = "Cedar Example LLC"
const proposedAddress = "19 Grove St"

func (w *world) contributionSteps(sc *godog.ScenarioContext) {
	var suggestion, landlord, property int64
	sc.Step("^I suggest a new landlord and property together$", func() error {
		payload := map[string]string{"name": proposedLandlord, "kind": "LLC", "address": proposedAddress, "city": "Baltimore", "state": "MD", "zip": "21201", "role": "landlord", "details": "Tenant proposed a public rental address."}
		return w.call("POST", "/submissions", payload, false)
	})
	sc.Step("^I suggest only a new (landlord|property)$", func(kind string) error {
		payload := map[string]string{"name": proposedLandlord, "kind": "LLC"}
		if kind == "property" {
			payload = map[string]string{"address": proposedAddress, "city": "Baltimore", "state": "MD", "zip": "21201"}
		}
		return w.call("POST", "/submissions", payload, false)
	})
	sc.Step("^my directory suggestion is pending$", func() error {
		if e := w.expect(201); e != nil {
			return e
		}
		var ok bool
		suggestion, ok = number(w.response["id"])
		if !ok || suggestion <= 0 || w.response["status"] != "pending" {
			return fmt.Errorf("unexpected pending submission: %v", w.response)
		}
		return nil
	})
	sc.Step("^the proposed landlord and address are absent from public search$", func() error {
		for _, path := range []string{"/landlords?q=" + url.QueryEscape(proposedLandlord), "/properties?q=" + url.QueryEscape(proposedAddress)} {
			if e := w.call("GET", path, nil, false); e != nil {
				return e
			}
			rows, e := w.list("items")
			if e != nil {
				return e
			}
			if len(rows) != 0 {
				return fmt.Errorf("unapproved suggestion appeared in %s", path)
			}
		}
		return nil
	})
	approve := func(staff bool) error {
		return w.call("PATCH", fmt.Sprintf("/admin/submissions/%d", suggestion), map[string]string{"status": "approved", "reason": "Staff reviewed this proposed rental and its source."}, staff)
	}
	sc.Step("^I try to approve my own directory suggestion$", func() error { return approve(false) })
	sc.Step("^staff approves the standalone suggestion$", func() error {
		if e := approve(true); e != nil {
			return e
		}
		return w.expect(200)
	})
	sc.Step("^only the suggested (landlord|property) becomes public with no new relationship$", func(kind string) error {
		if w.response["relationship_id"] != nil {
			return fmt.Errorf("unexpected inferred relationship: %v", w.response)
		}
		path := "/landlords?q=" + url.QueryEscape(proposedLandlord)
		if kind == "property" {
			path = "/properties?q=" + url.QueryEscape(proposedAddress)
		}
		id, ok := number(w.response[kind+"_id"])
		if !ok || id <= 0 {
			return fmt.Errorf("no approved %s ID", kind)
		}
		if e := w.call("GET", path, nil, false); e != nil {
			return e
		}
		items, e := w.list("items")
		if e != nil {
			return e
		}
		if len(items) != 1 || items[0]["id"] != float64(id) {
			return fmt.Errorf("public search missing approved %s", kind)
		}
		return w.count("SELECT count(*) FROM relationships", 2)
	})
	sc.Step("^staff approves the directory suggestion$", func() error {
		if e := approve(true); e != nil {
			return e
		}
		if e := w.ok(); e != nil {
			return e
		}
		landlord, _ = number(w.response["landlord_id"])
		property, _ = number(w.response["property_id"])
		if w.response["status"] != "approved" || landlord <= 0 || property <= 0 {
			return fmt.Errorf("approval returned no published directory identifiers: %v", w.response)
		}
		return nil
	})
	sc.Step("^the public profile links the suggested property as tenant-submitted$", func() error {
		if e := w.profile(landlord); e != nil {
			return e
		}
		rows, e := w.list("properties")
		if e != nil {
			return e
		}
		if w.response["name"] != proposedLandlord || len(rows) != 1 {
			return fmt.Errorf("published suggestion has incorrect public profile: %v", w.response)
		}
		row := rows[0]
		id, _ := number(row["id"])
		title, _ := row["source_title"].(string)
		if id != property || row["address"] != proposedAddress || row["verification"] != "submitted" || row["role"] != "landlord" || title == "" || row["observed_at"] == nil {
			return fmt.Errorf("missing public provenance: %v", row)
		}
		return forbiddenFields(w.response)
	})
	sc.Step("^the approved address is discoverable by property search$", func() error {
		if e := w.call("GET", "/properties?q="+url.QueryEscape(proposedAddress)+"&state=MD", nil, false); e != nil {
			return e
		}
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		if len(rows) != 1 || rows[0]["id"] != float64(property) {
			return fmt.Errorf("expected one matching property, got %v", rows)
		}
		return nil
	})
	sc.Step("^the public cannot read the pending submission$", func() error {
		if e := w.call("GET", fmt.Sprintf("/submissions/%d", suggestion), nil, false); e != nil {
			return e
		}
		return w.expect(404)
	})
	sc.Step("^its public source proof omits the tenant and private moderation details$", func() error {
		if e := w.call("GET", fmt.Sprintf("/submissions/%d", suggestion), nil, false); e != nil {
			return e
		}
		if e := w.ok(); e != nil {
			return e
		}
		if w.response["landlord_id"] != float64(landlord) || w.response["property_id"] != float64(property) || w.response["role"] != "landlord" || w.response["approved_at"] == nil {
			return fmt.Errorf("public proof lacks its approved relationship: %v", w.response)
		}
		for _, field := range []string{"handle", "account_id", "reason", "details", "proposal"} {
			if _, exists := w.response[field]; exists {
				return fmt.Errorf("private submission information in public proof: %s", field)
			}
		}
		return nil
	})
	sc.Step("^I submit a review attached to the approved landlord and property$", func() error {
		p := w.reviewPayload()
		p["property_id"] = property
		return w.call("POST", fmt.Sprintf("/landlords/%d/reviews", landlord), p, false)
	})
	sc.Step("^the replay returns the original suggestion$", func() error {
		if e := w.expect(200); e != nil {
			return e
		}
		id, _ := number(w.response["id"])
		if id != suggestion || w.response["status"] != "pending" {
			return fmt.Errorf("duplicate did not find pending suggestion: %v", w.response)
		}
		return nil
	})
	sc.Step("^the staff queue contains a single matching suggestion$", func() error {
		if e := w.call("GET", "/admin/submissions", nil, true); e != nil {
			return e
		}
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		if len(rows) != 1 || rows[0]["id"] != float64(suggestion) {
			return fmt.Errorf("unexpected staff suggestions: %v", rows)
		}
		return nil
	})
}
