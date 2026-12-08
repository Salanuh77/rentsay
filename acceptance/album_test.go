package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
	"net/url"
)

func (w *world) albumSteps(sc *godog.ScenarioContext) {
	sc.Step(`^a landlord with fifty-one documented property relationships$`, func() error {
		if e := w.fixture(); e != nil {
			return e
		}
		_, e := w.pool.Exec(w.ctx, `INSERT INTO properties(identity_key,address,city,state,zip,point)
 SELECT 'album-test-'||v,v||' Elm Rd','Baltimore','MD','21201',ST_SetSRID(ST_MakePoint(-76.60,39.29),4326) FROM generate_series(2,51) v;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
 SELECT (SELECT id FROM landlords WHERE identity_key='fixture:md'),id,'test-md',identity_key,'manager','documented',1 FROM properties WHERE identity_key LIKE 'album-test-%'`)
		return e
	})
	sc.Step(`^only its last property has a licensed photograph$`, func() error {
		_, e := w.pool.Exec(w.ctx, `INSERT INTO property_photo_sync(publisher) VALUES('gherkin');
 INSERT INTO property_photos(property_id,publisher,external_key,address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at)
 SELECT id,'gherkin','photo',address,city,state,zip,'https://example.org/photo.jpg','https://example.org/file','https://example.org/parcel','CC BY','https://example.org/license','Fixture artist','51 Elm Road',now()
 FROM properties WHERE identity_key='album-test-51'`)
		return e
	})
	base := func(kind string) string { return fmt.Sprintf("/landlords/%d/%s", w.maryland, kind) }
	sc.Step(`^I open that landlord's photo album$`, func() error { return w.call("GET", base("photos"), nil, false) })
	sc.Step(`^the album shows that building with the photographer and source$`, func() error {
		rows, _ := w.response["items"].([]any)
		if w.status != 200 || len(rows) != 1 {
			return fmt.Errorf("expected one published photo")
		}
		x := rows[0].(map[string]any)
		if x["address"] != "51 Elm Rd" || x["attribution"] != "Fixture artist" || x["source_url"] != "https://example.org/file" || x["relationship_status"] != "current" {
			return fmt.Errorf("incomplete licensed photo evidence")
		}
		return nil
	})
	sc.Step(`^the photo album is empty$`, func() error {
		rows, ok := w.response["items"].([]any)
		if w.status != 200 || !ok || len(rows) != 0 {
			return fmt.Errorf("expected an empty photo album")
		}
		return nil
	})
	sc.Step(`^I open that landlord's mapped-property album$`, func() error { return w.call("GET", base("mapped-properties")+"?limit=30", nil, false) })
	sc.Step(`^I can page through fifty-one mapped property addresses$`, func() error {
		rows, ok := w.response["items"].([]any)
		after, has := w.response["next_cursor"].(string)
		if !ok || len(rows) != 30 || !has {
			return fmt.Errorf("expected thirty mapped addresses and a cursor")
		}
		seen := map[float64]bool{}
		for _, v := range rows {
			seen[v.(map[string]any)["property_id"].(float64)] = true
		}
		if e := w.call("GET", base("mapped-properties")+"?limit=30&cursor="+url.QueryEscape(after), nil, false); e != nil {
			return e
		}
		for _, v := range w.response["items"].([]any) {
			x := v.(map[string]any)
			if x["lon"] == nil || x["lat"] == nil {
				return fmt.Errorf("missing coordinates")
			}
			seen[x["property_id"].(float64)] = true
		}
		if len(seen) != 51 || w.response["next_cursor"] != nil {
			return fmt.Errorf("mapped-page coverage %d", len(seen))
		}
		return nil
	})
}
