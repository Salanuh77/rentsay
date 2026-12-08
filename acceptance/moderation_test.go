package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
	"strings"
)

const representativeReply = "Thanks for describing your experience. We will share this feedback with our team."

func (w *world) moderationSteps(sc *godog.ScenarioContext) {
	var statuses []int
	var requestID int64
	sc.Step("^I submit overlapping Maryland tenancies concurrently$", func() error {
		type result struct {
			status int
			err    error
		}
		start := make(chan struct{})
		results := make(chan result, 2)
		for _, month := range []string{"2021-02", "2021-04"} {
			go func(month string) {
				duplicate := *w
				payload := duplicate.reviewPayload()
				payload["start_month"] = month
				<-start
				err := duplicate.submit(payload)
				results <- result{duplicate.status, err}
			}(month)
		}
		close(start)
		for range 2 {
			r := <-results
			if r.err != nil {
				return r.err
			}
			statuses = append(statuses, r.status)
		}
		return nil
	})
	sc.Step("^one submission succeeds and one is a duplicate$", func() error {
		if len(statuses) != 2 || !((statuses[0] == 201 && statuses[1] == 409) || (statuses[0] == 409 && statuses[1] == 201)) {
			return fmt.Errorf("concurrent statuses %v", statuses)
		}
		return nil
	})
	sc.Step("^I review the successor for a tenancy ending before the transfer$", func() error {
		return w.call("POST", fmt.Sprintf("/landlords/%d/reviews", w.oregon), w.reviewPayload(), false)
	})
	sc.Step("^a verified Maryland representative responds to my review$", func() error {
		if err := w.call("POST", "/auth/register", map[string]string{"handle": "fixture_rep", "password": password}, false); err != nil {
			return err
		}
		if err := w.ok(); err != nil {
			return err
		}
		var account int64
		if err := w.pool.QueryRow(w.ctx, "SELECT id FROM accounts WHERE handle='fixture_rep'").Scan(&account); err != nil {
			return err
		}
		grant := map[string]any{"account_id": account, "landlord_id": w.maryland, "approved": true, "reason": "Staff verified representation in a test registration record."}
		if err := w.call("POST", "/admin/representatives", grant, true); err != nil {
			return err
		}
		if err := w.ok(); err != nil {
			return err
		}
		if err := w.call("POST", fmt.Sprintf("/reviews/%d/response", w.review), map[string]string{"body": representativeReply}, false); err != nil {
			return err
		}
		return w.expect(201)
	})
	sc.Step("^the public review has no landlord response$", func() error {
		r, err := w.onePublicReview()
		if err != nil {
			return err
		}
		if r["response"] != nil {
			return fmt.Errorf("unmoderated response visible: %v", r["response"])
		}
		return nil
	})
	sc.Step("^a moderator approves the representative response$", func() error {
		if err := w.call("PATCH", fmt.Sprintf("/admin/responses/%d", w.review), map[string]string{"status": "published", "reason": "Representative reply addresses the renter feedback."}, true); err != nil {
			return err
		}
		return w.ok()
	})
	sc.Step("^the representative response accompanies my original review$", func() error {
		r, err := w.onePublicReview()
		if err != nil {
			return err
		}
		if r["response"] != representativeReply || r["handle"] != alias {
			return fmt.Errorf("unexpected review response pairing: %v", r)
		}
		return nil
	})
	sc.Step("^there is one publication audit event$", func() error {
		return w.count("SELECT count(*) FROM moderation_audit WHERE operation='reviews.published'", 1)
	})
	sc.Step("^staff confirm private tenancy verification$", func() error {
		_, err := w.pool.Exec(w.ctx, `INSERT INTO verification_records(review_id,method,private_object_key,verified) VALUES ($1,'private document','sensitive-test-object/key',true)`, w.review)
		return err
	})
	sc.Step("^the public review is verified$", func() error {
		r, err := w.onePublicReview()
		if err != nil {
			return err
		}
		if r["verified"] != true || strings.Contains(fmt.Sprint(r), "sensitive-test-object") {
			return fmt.Errorf("invalid public verification representation")
		}
		return nil
	})
	sc.Step("^I dispute the published review$", func() error {
		if err := w.call("POST", "/requests", map[string]any{"kind": "dispute", "review_id": w.review, "details": "Please check the case against the official maintenance log."}, false); err != nil {
			return err
		}
		if err := w.ok(); err != nil {
			return err
		}
		id, ok := number(w.response["id"])
		if !ok {
			return fmt.Errorf("missing dispute id")
		}
		requestID = id
		return nil
	})
	sc.Step("^staff resolve the submitted dispute$", func() error {
		if err := w.call("PATCH", fmt.Sprintf("/admin/requests/%d", requestID), map[string]string{"status": "resolved", "reason": "Checked the available evidence and recorded the decision."}, true); err != nil {
			return err
		}
		return w.ok()
	})
	sc.Step("^the closed dispute has a moderation audit event$", func() error {
		return w.count("SELECT count(*) FROM moderation_reports r JOIN moderation_audit a ON a.target=r.id AND a.operation='requests.resolved' WHERE r.status='resolved' AND r.kind='dispute'", 1)
	})
}
func (w *world) onePublicReview() (map[string]any, error) {
	rows, err := w.list("reviews")
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, fmt.Errorf("expected one published review, found %d", len(rows))
	}
	return rows[0], nil
}
