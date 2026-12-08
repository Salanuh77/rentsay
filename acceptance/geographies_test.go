package acceptance_test

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/cucumber/godog"
)

func (w *world) censusFixture() error {
	_, err := w.pool.Exec(w.ctx, `INSERT INTO census_boundary_sources VALUES
	 ('sample-state',2025,'state','us','cartographic','https://example.test/state',null,repeat('1',64),1,now(),now()),
	 ('sample-place',2025,'place','us','cartographic','https://example.test/place',null,repeat('2',64),1,now(),now());
	 INSERT INTO census_geographies(dataset,geoid,name,state_fips,state_code,geom) SELECT dataset,CASE WHEN layer='state' THEN '24' ELSE '2404000' END,
	 'Sample area','24','MD',ST_Multi(ST_MakeEnvelope(-77,39,-76,40,4326)) FROM census_boundary_sources;
	 INSERT INTO census_boundary_parts SELECT dataset,geoid,(ST_Dump(geom)).geom FROM census_geographies;
	 UPDATE properties SET point=NULL WHERE identity_key='fixture:or'`)
	return err
}

func (w *world) censusSteps(sc *godog.ScenarioContext) {
	sc.Step("^published state and place polygons cover the Maryland rental point$", w.censusFixture)
	sc.Step("^I look up the Maryland rental's Census areas$", func() error {
		return w.call("GET", fmt.Sprintf("/properties/%d/geographies", w.mdProperty), nil, false)
	})
	sc.Step("^both overlapping areas retain their own GEOID and publisher vintage$", func() error {
		rows, err := w.list("items")
		if err != nil {
			return err
		}
		seen := map[any]bool{}
		for _, row := range rows {
			if row["vintage"] != float64(2025) || row["source_url"] == nil {
				return fmt.Errorf("missing boundary provenance: %v", row)
			}
			seen[row["geoid"]] = true
		}
		if len(seen) != 2 || !seen["24"] || !seen["2404000"] {
			return fmt.Errorf("unexpected overlapping areas: %v", rows)
		}
		return nil
	})
}

func TestCensusGeographyMemberships(t *testing.T) {
	admin := testDatabase(t)
	var w world
	t.Cleanup(func() {
		if err := w.close(admin); err != nil {
			t.Error(err)
		}
	})
	if err := w.open(t.Context(), admin); err != nil {
		t.Fatal(err)
	}
	if err := w.fixture(); err != nil {
		t.Fatal(err)
	}
	if err := w.censusFixture(); err != nil {
		t.Fatal(err)
	}
	get := func(path string, status int) {
		t.Helper()
		if err := w.call("GET", path, nil, false); err != nil {
			t.Fatal(err)
		}
		if err := w.expect(status); err != nil {
			t.Fatal(err)
		}
	}
	get("/geographies/layers", 200)
	layers, err := w.list("items")
	if err != nil || len(layers) != 2 {
		t.Fatalf("layers %v, %v", layers, err)
	}
	get("/geographies?q=Sample&limit=1", 200)
	page, _ := w.list("items")
	if len(page) != 1 {
		t.Fatal(page)
	}
	cursor, ok := w.response["next_cursor"].(string)
	if !ok {
		t.Fatal(w.response)
	}
	get("/geographies?q=Sample&limit=1&after="+url.QueryEscape(cursor), 200)
	next, _ := w.list("items")
	if len(next) != 1 || next[0]["geoid"] == page[0]["geoid"] || w.response["next_cursor"] != nil {
		t.Fatal(w.response)
	}
	get("/geographies?q=2404000&state_fips=24", 200)
	matched, _ := w.list("items")
	if len(matched) != 1 || matched[0]["geoid"] != "2404000" {
		t.Fatal(matched)
	}
	get("/geographies/sample-place/2404000", 200)
	if w.response["type"] != "Feature" || w.response["geometry"].(map[string]any)["type"] != "MultiPolygon" {
		t.Fatal(w.response)
	}
	get(fmt.Sprintf("/properties/%d/geographies", w.mdProperty), 200)
	areas, _ := w.list("items")
	if len(areas) != 2 || w.response["has_point"] != true {
		t.Fatal(w.response)
	}
	get(fmt.Sprintf("/properties/%d/geographies", w.orProperty), 200)
	areas, _ = w.list("items")
	if len(areas) != 0 || w.response["has_point"] != false {
		t.Fatal(w.response)
	}
	get("/geographies?after=bad", 400)
	get("/geographies?limit=5000", 400)
	get("/properties/99999/geographies", 404)
}
