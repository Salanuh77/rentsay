package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
	"net/url"
)

func (w *world) discoverySteps(sc *godog.ScenarioContext) {
	sc.Step("^two distinct landlords named Cedar Homes manage homes in different states$", w.fixture)
	sc.Step(`^I search for "([^"]+)" in "([^"]+)"$`, w.search)
	sc.Step(`^I search for "([^"]+)" nationwide$`, func(q string) error { return w.search(q, "") })
	sc.Step("^both distinct landlord identifiers appear$", func() error {
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		var ids []int64
		for _, r := range rows {
			id, ok := number(r["id"])
			if !ok {
				return fmt.Errorf("bad id: %v", r)
			}
			ids = append(ids, id)
		}
		return w.both(ids)
	})
	sc.Step("^each directory row identifies its own documented rental address and coordinates for imagery$", func() error {
		rows, err := w.list("items")
		if err != nil {
			return err
		}
		for _, row := range rows {
			landlord, _ := number(row["id"])
			id, address, lat, lon := w.mdProperty, "110 Juniper Lane", 39.293, -76.616
			if landlord == w.oregon {
				id, address, lat, lon = w.orProperty, "220 Larch Street", 45.524, -122.676
			}
			property, _ := row["representative_property"].(map[string]any)
			propertyID, _ := number(property["id"])
			if propertyID != id || property["address"] != address || property["lat"] != lat || property["lon"] != lon ||
				property["relationship_status"] != "current" || property["verification"] != "documented" || property["role"] != "manager" {
				return fmt.Errorf("landlord %d expected its current documented property %d at %s, got %v", landlord, id, address, property)
			}
			if row["photo_property"] != nil || row["album_url"] != nil {
				return fmt.Errorf("geographic imagery incorrectly advertised as an exact photo for %d", landlord)
			}
		}
		return nil
	})
	sc.Step("^the Maryland management relationship has ended$", func() error {
		_, err := w.pool.Exec(w.ctx, "UPDATE relationships SET effective_to=current_date-1 WHERE landlord_id=$1", w.maryland)
		return err
	})
	sc.Step("^its directory row has no current representative rental$", func() error {
		rows, err := w.list("items")
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0]["representative_property"] != nil || rows[0]["location_status"] != "historical" {
			return fmt.Errorf("expected only a historical location, got %v", rows)
		}
		return nil
	})
	sc.Step("^the results contain only the Maryland landlord$", func() error {
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			return fmt.Errorf("expected one Maryland result, got %d", len(rows))
		}
		id, _ := number(rows[0]["id"])
		if id != w.maryland {
			return fmt.Errorf("unexpected landlord %d", id)
		}
		return nil
	})
	sc.Step("^I search within 3 km of the Maryland property$", func() error { return w.call("GET", "/landlords?lat=39.293&lon=-76.616&radius_km=3", nil, false) })
	sc.Step("^the results contain no landlords$", func() error {
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		if len(rows) != 0 {
			return fmt.Errorf("got %d results", len(rows))
		}
		return nil
	})
	sc.Step("^I open the Maryland landlord profile$", func() error { return w.profile(w.maryland) })
	sc.Step("^the Maryland address identifies the official source and management role$", func() error {
		rows, e := w.list("properties")
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			return fmt.Errorf("expected one property, got %d", len(rows))
		}
		r := rows[0]
		if r["address"] != "110 Juniper Lane" || r["role"] != "manager" || r["source_title"] != "Test Maryland Register" || r["source_url"] != "https://example.org/fixture/md" || r["verification"] != "documented" || r["observed_at"] == nil {
			return fmt.Errorf("unexpected relationship: %v", r)
		}
		return nil
	})
	sc.Step("^the unrated profile has zero reviews and no average$", w.unrated)
	sc.Step("^I open the coverage directory$", func() error { return w.call("GET", "/coverage", nil, false) })
	sc.Step("^the Maryland source has 20 upstream rows and 1 indexed record$", func() error {
		rows, e := w.list("items")
		if e != nil {
			return e
		}
		for _, r := range rows {
			if r["state"] == "MD" {
				up, _ := number(r["upstream_records"])
				indexed, _ := number(r["indexed_records"])
				if up == 20 && indexed == 1 {
					return nil
				}
				return fmt.Errorf("incorrect coverage %v", r)
			}
		}
		return fmt.Errorf("missing Maryland coverage")
	})
	sc.Step("^I page through both same-name landlords one at a time$", func() error {
		cursor := ""
		for page := 0; page < 2; page++ {
			path := "/landlords?q=Cedar+Homes&limit=1"
			if cursor != "" {
				path += "&cursor=" + url.QueryEscape(cursor)
			}
			if e := w.call("GET", path, nil, false); e != nil {
				return e
			}
			rows, e := w.list("items")
			if e != nil {
				return e
			}
			if len(rows) != 1 {
				return fmt.Errorf("page %d has %d items", page, len(rows))
			}
			id, _ := number(rows[0]["id"])
			w.pageIDs = append(w.pageIDs, id)
			v := w.response["next_cursor"]
			if page == 0 && (v == nil || v == "") {
				return fmt.Errorf("missing continuation")
			}
			if page == 1 && v != nil && v != "" {
				return fmt.Errorf("unexpected continuation: %v", v)
			}
			cursor = fmt.Sprint(v)
		}
		return nil
	})
	sc.Step("^each of the two identifiers appears once$", func() error { return w.both(w.pageIDs) })
}
func (w *world) both(ids []int64) error {
	if len(ids) != 2 || !(ids[0] == w.maryland && ids[1] == w.oregon || ids[1] == w.maryland && ids[0] == w.oregon) {
		return fmt.Errorf("expected both distinct landlord identifiers, got %v", ids)
	}
	return nil
}
