package propertyphotos

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestSingleBuildingEvidence(t *testing.T) {
	data, e := os.ReadFile("testdata/commons-ogden.json")
	if e != nil {
		t.Fatal(e)
	}
	var reply commonsResponse
	if e = json.Unmarshal(data, &reply); e != nil {
		t.Fatal(e)
	}
	p := reply.Query.Pages[0]
	c := cityCatalog{city: "Minneapolis", state: "MN"}
	idx := addressIndex{}
	r := rentalEvidence{propertyKey: "verified-license", address: "66 12TH ST S", city: c.city, state: c.state, evidence: "https://example.test/city-record"}
	idx.add(r)
	for _, tc := range []struct{ desc, status string }{
		{"Ogden Apartments, 66 S 12th Street, Minneapolis, Minnesota.", "eligible"},
		{"Ogden Apartments, 66 12th Street South, Minneapolis, Minnesota.", "eligible"},
		{"Apartments at 66 12th St N, Minneapolis.", "review"},
		{"View from 66 S 12th St, Minneapolis, towards an apartment building.", "review"},
		{"Apartments at 66 S 12th St and 12 N Pine Ave, Minneapolis.", "review"},
		{"Apartment in St Paul, 66 S 12th St.", "review"},
		{"Ogden Apartments, 66–68 S 12th St, Minneapolis.", "review"},
		{"Apartments at 66 S 12th St unit 4, Minneapolis.", "review"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			m := p.ImageInfo[0].ExtMetadata["ImageDescription"]
			m.Value = tc.desc
			p.ImageInfo[0].ExtMetadata["ImageDescription"] = m
			if got := classifyImage(c, p, idx, nil); got.Disposition != tc.status {
				t.Errorf("status %s, reason %s", got.Disposition, got.Reason)
			}
		})
	}
	second := r
	second.propertyKey = "another-property"
	idx.add(second)
	if got := idx.matches("66 S 12th St, Minneapolis."); len(got) != 2 {
		t.Fatal("collapsed distinct properties at same address")
	}
	if got := classifyImage(c, p, idx, map[string]bool{p.Title: true}); got.Disposition != "excluded" {
		t.Fatal("duplicate reviewed photo")
	}
	t.Run("statewide registrations require an explicit matching city and state", func(t *testing.T) {
		area := cityCatalog{state: "MN", stateName: "Minnesota"}
		one := addressIndex{}
		one.add(r)
		for text, status := range map[string]string{
			"Ogden Apartments at 66 12th Street South, Minneapolis, Minnesota.": "eligible",
			"Ogden Apartments at 66 12th Street South, Minneapolis, MN.":        "eligible",
			"Ogden Apartments at 66 12th Street South, Minneapolis, Kansas.":    "review",
			"Ogden Apartments at 66 12th Street South, Minnesota.":              "review",
		} {
			value := p.ImageInfo[0].ExtMetadata["ImageDescription"]
			value.Value = text
			p.ImageInfo[0].ExtMetadata["ImageDescription"] = value
			if got := classifyImage(area, p, one, nil); got.Disposition != status {
				t.Errorf("%s: %s", text, got.Disposition)
			}
		}
	})
}

func TestBostonPhotoProofShowsOnlyTheAssessedSite(t *testing.T) {
	const dataset = "https://data.boston.gov/dataset/property-assessment/resource/assessment-fixture"
	link, e := url.Parse(bostonPhotoProof(dataset, "000123"))
	if e != nil {
		t.Fatal(e)
	}
	q := link.Query()
	if q.Get("resource_id") != "assessment-fixture" || q.Get("filters") != `{"PID":"000123"}` || strings.Contains(q.Get("fields"), "OWNER") || !strings.Contains(q.Get("fields"), "ST_NAME") {
		t.Fatal("incomplete or overbroad site evidence:", link)
	}
	if bostonPhotoProof("https://example.invalid/assessment", "000123") != "" {
		t.Fatal("accepted an unrelated publisher")
	}
}
