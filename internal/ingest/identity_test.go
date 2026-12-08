package ingest

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRentalLicenseUsesOnlyPublicRentalAddress(t *testing.T) {
	s := sourceFor(t, "MN", "minneapolis-licenses")
	raw := map[string]any{"licenseNumber": "fixture-184", "ownerName": "Fixture Rental LLC", "address": "145 Example Street", "latitude": 44.98, "longitude": -93.27,
		"ownerAddress": "private-mailing-address", "ownerPhone": "private-telephone", "ownerEmail": "private-email", "agentName": "unverified-agent"}
	record, ok := normalize(s, raw)
	if !ok || record.Role != "owner" || record.Kind != "LLC" || record.Address != "145 Example Street" || record.City != "Minneapolis" || record.State != "MN" {
		t.Fatalf("unexpected rental-license mapping: %+v", record)
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private-mailing-address", "private-telephone", "private-email", "unverified-agent"} {
		if strings.Contains(string(data), private) {
			t.Errorf("unapproved field in normalized record: %s", private)
		}
	}
	raw["licenseNumber"] = "fixture-985"
	next, ok := normalize(s, raw)
	if !ok || record.Identity == next.Identity {
		t.Fatal("same-name owner labels on unrelated licenses should remain separate until verified")
	}
}
func TestPublisherBuildingNumberDisambiguation(t *testing.T) {
	s := sourceFor(t, "FL", "public-buildings")
	raw := fixtureAttributes(t)
	raw["NATIONAL_BLDG_ID"] = "repeated-id"
	raw["BUILDING_NUMBER"] = "1"
	first, ok := normalize(s, raw)
	if !ok {
		t.Fatal("usable building record discarded")
	}
	raw["BUILDING_NUMBER"] = "2"
	next, ok := normalize(s, raw)
	if !ok || first.Property == next.Property || next.Identity != first.Identity {
		t.Fatal("buildings under the same stable authority should stay separately addressable")
	}
	delete(raw, "DEVELOPMENT_CODE")
	if _, ok = normalize(s, raw); ok {
		t.Fatal("accepted incomplete building identity")
	}
}
