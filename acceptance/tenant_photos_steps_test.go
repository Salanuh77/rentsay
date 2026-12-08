package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
)

func (w *world) tenantPhotoSteps(sc *godog.ScenarioContext) {
	var id int64
	sc.Step("^a processed photo is waiting on its tenant's unpublished review$", func() error {
		if e := w.fixture(); e != nil {
			return e
		}
		if e := w.loginOrRegister("register"); e != nil {
			return e
		}
		if e := w.submit(w.reviewPayload()); e != nil {
			return e
		}
		return w.pool.QueryRow(w.ctx, "INSERT INTO tenant_photos(account_id,property_id,review_id,raw_key,display_key,mime,expected_bytes,caption,rights_version,status) SELECT account_id,property_id,id,'fixture/raw','fixture/display','image/jpeg',20,'Exterior wall',1,'pending' FROM reviews WHERE id=$1 RETURNING id", w.review).Scan(&id)
	})
	sc.Step("^that property has (\\d+) public tenant photos$", func(want int) error {
		if e := w.call("GET", fmt.Sprintf("/properties/%d/tenant-photos", w.mdProperty), nil, false); e != nil {
			return e
		}
		got, ok := w.response["items"].([]any)
		if !ok || len(got) != want {
			return fmt.Errorf("expected %d public photos, got %v", want, got)
		}
		return nil
	})
	sc.Step("^staff approve the tenant photo$", func() error {
		if e := w.call("PATCH", fmt.Sprintf("/admin/tenant-photos/%d", id), map[string]string{"status": "approved", "reason": "The exterior wall is safely visible."}, true); e != nil {
			return e
		}
		return w.expect(200)
	})
	sc.Step("^the attached review is published$", func() error {
		if e := w.moderate("published", true); e != nil {
			return e
		}
		return w.expect(200)
	})
	sc.Step("^the photographer removes their tenant photo$", func() error {
		if e := w.call("DELETE", fmt.Sprintf("/tenant-photos/%d", id), map[string]any{}, false); e != nil {
			return e
		}
		return w.expect(200)
	})
}
