package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
)

func (w *world) partnerListingSteps(sc *godog.ScenarioContext) {
	sc.Step("^a publisher licenses a studio listing for the Maryland rental$", func() error {
		tx, err := w.pool.Begin(w.ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(w.ctx)
		_, err = tx.Exec(w.ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES('partner-graphql/MD/fixture','MD','partner-graphql','Fixture licensed publisher','https://publisher.example','https://publisher.example/terms',0,false,now(),current_date,99);
 INSERT INTO partner_listing_agreements(source_id,endpoint_hash,listing_host,display_until,fields,active) VALUES('partner-graphql/MD/fixture','fixture','publisher.example',now()+interval '1 hour',7,true)`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(w.ctx, `WITH unit AS(INSERT INTO rental_units(property_id,unit_ref,source_id,external_id,label,bedrooms,bathrooms,updated_at) VALUES($1,'fixture:U2','partner-graphql/MD/fixture','U2','Unit B',0,1,now()) RETURNING id)
 INSERT INTO rental_listings(property_id,source_id,external_id,url,expires,unit_id,monthly_usd_cents) SELECT $1,'partner-graphql/MD/fixture','L1','https://publisher.example/listing',current_date+7,unit.id,105050 FROM unit`, w.mdProperty)
		if err != nil {
			return err
		}
		return tx.Commit(w.ctx)
	})
	sc.Step("^I see the licensed studio rent and its publisher$", func() error {
		rows, err := w.list("listings")
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r["source_title"] == "Fixture licensed publisher" && r["property_id"] == float64(w.mdProperty) && r["bedrooms"] == float64(0) && r["unit_label"] == "Unit B" && r["monthly_usd_cents"] == float64(105050) && r["source_record_id"] == nil {
				return nil
			}
		}
		return fmt.Errorf("missing licensed studio on reviewed rental: %v", rows)
	})
	sc.Step("^the publisher's listing agreement expires$", func() error {
		_, e := w.pool.Exec(w.ctx, `UPDATE partner_listing_agreements SET display_until=now()-interval '1 second' WHERE source_id='partner-graphql/MD/fixture'`)
		return e
	})
	sc.Step("^I see no partner listing$", func() error {
		rows, e := w.list("listings")
		if e != nil {
			return e
		}
		for _, r := range rows {
			if r["source_title"] == "Fixture licensed publisher" {
				return fmt.Errorf("expired partner remained visible")
			}
		}
		return nil
	})
}
