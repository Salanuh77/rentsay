package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
	"strconv"
)

func (w *world) reviewPayload() map[string]any {
	return map[string]any{
		"property_id": w.mdProperty, "start_month": "2021-02", "end_month": "2022-08", "rating": 4,
		"body":             "The repair team responded within a day and kept me informed about the work.",
		"would_rent_again": true, "scores": map[string]int{"maintenance": 4},
	}
}
func (w *world) submit(payload map[string]any) error {
	e := w.call("POST", fmt.Sprintf("/landlords/%d/reviews", w.maryland), payload, false)
	if e == nil && w.status == 201 {
		id, ok := number(w.response["id"])
		if !ok {
			return fmt.Errorf("missing created review id")
		}
		w.review = id
	}
	return e
}
func (w *world) moderate(status string, authorized bool) error {
	return w.call("PATCH", fmt.Sprintf("/admin/reviews/%d", w.review), map[string]string{"status": status, "reason": "Reviewed the fictional test submission and its supporting context."}, authorized)
}
func (w *world) reviewSteps(sc *godog.ScenarioContext) {
	sc.Step("^I submit a four-star Maryland review$", func() error { return w.submit(w.reviewPayload()) })
	sc.Step("^the review is pending$", func() error {
		if e := w.expect(201); e != nil {
			return e
		}
		if w.response["status"] != "pending" {
			return fmt.Errorf("unexpected review state %v", w.response["status"])
		}
		return nil
	})
	sc.Step("^a moderator publishes my review$", func() error {
		if e := w.moderate("published", true); e != nil {
			return e
		}
		return w.ok()
	})
	sc.Step("^a moderator rejects my review$", func() error {
		if e := w.moderate("rejected", true); e != nil {
			return e
		}
		return w.ok()
	})
	sc.Step("^my public review shows my alias and four-star category score$", func() error {
		rows, e := w.list("reviews")
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			return fmt.Errorf("expected one published review, got %d", len(rows))
		}
		r := rows[0]
		scores, _ := r["scores"].(map[string]any)
		score, _ := number(scores["maintenance"])
		average, _ := number(w.response["rating"])
		count, _ := number(w.response["review_count"])
		if r["handle"] != alias || score != 4 || average != 4 || count != 1 {
			return fmt.Errorf("unexpected public review %v, average %v, count %v", r, average, count)
		}
		return nil
	})
	sc.Step("^private tenancy and account fields are absent$", func() error { return forbiddenFields(w.response) })
	sc.Step("^exactly one review is stored$", func() error { return w.count("SELECT count(*) FROM reviews", 1) })
	sc.Step("^no reviews are stored$", func() error { return w.count("SELECT count(*) FROM reviews", 0) })
	sc.Step("^I review the Maryland landlord with the other landlord's property$", func() error { p := w.reviewPayload(); p["property_id"] = w.orProperty; return w.submit(p) })
	sc.Step("^another landlord takes over the Maryland property$", func() error {
		tx, e := w.pool.Begin(w.ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(w.ctx)
		if _, e = tx.Exec(w.ctx, "UPDATE relationships SET effective_to='2023-05-31',withdrawn_at='2023-06-01' WHERE landlord_id=$1 AND property_id=$2", w.maryland, w.mdProperty); e != nil {
			return e
		}
		if _, e = tx.Exec(w.ctx, `INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from) VALUES ($1,$2,'test-md','unit-MD','manager','documented',1,'2023-06-01')`, w.oregon, w.mdProperty); e != nil {
			return e
		}
		return tx.Commit(w.ctx)
	})
	sc.Step("^I open the successor profile$", func() error { return w.profile(w.oregon) })
	sc.Step(`^I submit a review with "([^"]+)" set to "([^"]+)"$`, func(field, value string) error {
		p := w.reviewPayload()
		switch field {
		case "rating":
			n, e := strconv.Atoi(value)
			if e != nil {
				return e
			}
			p[field] = n
		case "scores":
			if value == "unknown" {
				p[field] = map[string]int{"imaginary": 4}
			} else {
				p[field] = map[string]int{"maintenance": 6}
			}
		default:
			p[field] = value
		}
		return w.submit(p)
	})
	sc.Step("^I try to publish it with my tenant session$", func() error { return w.moderate("published", false) })
	sc.Step("^the service denies staff access$", func() error {
		if w.status != 401 && w.status != 403 {
			return fmt.Errorf("unexpected moderator access status %d", w.status)
		}
		return nil
	})
}
