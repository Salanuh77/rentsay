package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
)

func (w *world) propertyScoreSteps(sc *godog.ScenarioContext) {
	sc.Step("^I rate laundry 3 and internet 5 on my Maryland property review$", func() error {
		payload := w.reviewPayload()
		payload["property_scores"] = map[string]int{"laundry": 3, "internet": 5}
		return w.submit(payload)
	})
	sc.Step("^my published amenity ratings identify the reviewed Maryland street address$", func() error {
		reviews, e := w.list("reviews")
		if e != nil {
			return e
		}
		if len(reviews) != 1 {
			return fmt.Errorf("expected one published review")
		}
		row := reviews[0]
		place, _ := row["property"].(map[string]any)
		scores, _ := row["property_scores"].(map[string]any)
		if place["id"] != float64(w.mdProperty) || place["address"] != "110 Juniper Lane" || place["state"] != "MD" || scores["laundry"] != float64(3) || scores["internet"] != float64(5) || row["start_month"] != nil || row["end_month"] != nil {
			return fmt.Errorf("unexpected public rental review %v", row)
		}
		return nil
	})
	sc.Step("^the building shows ([0-9]+) published tenant experiences?$", func(count int) error {
		rows, err := w.list("tenant_reviews")
		if err != nil {
			return err
		}
		if len(rows) != count {
			return fmt.Errorf("expected %d public tenant experiences, got %d", count, len(rows))
		}
		for _, row := range rows {
			if row["body"] == "" || row["handle"] == "" || row["landlord_id"] == nil || row["start_month"] != nil || row["account_id"] != nil {
				return fmt.Errorf("building review lost its subject or exposed private fields")
			}
		}
		return nil
	})
	sc.Step("^I score the Maryland building's noise ([0-9]+) and plumbing ([0-9]+) on my four-star landlord review$", func(noise, plumbing int) error {
		p := w.reviewPayload()
		p["property_scores"] = map[string]int{"noise": noise, "plumbing": plumbing}
		return w.submit(p)
	})
	sc.Step("^I open the (Maryland|other) property$", func(which string) error {
		property := w.mdProperty
		if which == "other" {
			property = w.orProperty
		}
		return w.call("GET", fmt.Sprintf("/properties/%d", property), nil, false)
	})
	sc.Step("^the property has no published category scores$", func() error {
		rows, e := w.list("scores")
		if e != nil {
			return e
		}
		if len(rows) != 0 {
			return fmt.Errorf("unexpected published scores: %v", rows)
		}
		return nil
	})
	checkScores := func(noiseAverage, noiseCount int) error {
		rows, e := w.list("scores")
		if e != nil {
			return e
		}
		if len(rows) != 2 {
			return fmt.Errorf("expected exactly noise and plumbing, received %v", rows)
		}
		wanted := map[string][2]int{"noise": {noiseAverage, noiseCount}, "plumbing": {5, 1}}
		for _, row := range rows {
			category, _ := row["category"].(string)
			value, ok := wanted[category]
			if !ok || row["average"] != float64(value[0]) || row["count"] != float64(value[1]) {
				return fmt.Errorf("unexpected aggregate: %v", row)
			}
			delete(wanted, category)
		}
		return nil
	}
	sc.Step("^the property shows noise 2 and plumbing 5 from one published tenant each$", func() error { return checkScores(2, 1) })
	sc.Step("^property noise averages 3 from two tenants and plumbing averages 5 from one$", func() error { return checkScores(3, 2) })
	sc.Step("^my review links the property and separates its noise score from landlord maintenance$", func() error {
		rows, e := w.list("reviews")
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			return fmt.Errorf("expected one public review: %v", rows)
		}
		row := rows[0]
		propertyScores, _ := row["property_scores"].(map[string]any)
		landlordScores, _ := row["scores"].(map[string]any)
		if row["property_id"] != float64(w.mdProperty) || len(propertyScores) != 2 || propertyScores["noise"] != float64(2) || propertyScores["plumbing"] != float64(5) || len(landlordScores) != 1 || landlordScores["maintenance"] != float64(4) {
			return fmt.Errorf("review scores or property reference are incorrect: %v", row)
		}
		return nil
	})
	sc.Step("^another tenant submits a two-star landlord review with only a four-star property noise score$", func() error {
		if e := w.call("POST", "/auth/register", map[string]string{"handle": "new_tenant", "password": password}, false); e != nil {
			return e
		}
		if e := w.expect(201); e != nil {
			return e
		}
		p := w.reviewPayload()
		p["rating"] = 2
		p["property_scores"] = map[string]int{"noise": 4}
		if e := w.submit(p); e != nil {
			return e
		}
		return w.expect(201)
	})
	sc.Step("^the landlord averages 3 from two overall reviews$", func() error {
		if e := w.ok(); e != nil {
			return e
		}
		if w.response["rating"] != float64(3) || w.response["review_count"] != float64(2) {
			return fmt.Errorf("landlord rating/count %v/%v", w.response["rating"], w.response["review_count"])
		}
		return nil
	})
	sc.Step("^I score the unrelated property on my Maryland landlord review$", func() error {
		p := w.reviewPayload()
		p["property_id"] = w.orProperty
		p["property_scores"] = map[string]int{"noise": 3}
		return w.submit(p)
	})
	sc.Step("^I score property noise without selecting a building$", func() error {
		p := w.reviewPayload()
		delete(p, "property_id")
		p["property_scores"] = map[string]int{"noise": 3}
		return w.submit(p)
	})
}
