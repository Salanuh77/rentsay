package metrolist

import (
	"encoding/json"
	"strings"
	"testing"
)

const example = `{"offer":"rent","incomeRestricted":true,"assignment":"first","id":"123-r-f","slug":"example",
 "listingDate":"2026-01-01T10:30:00","applicationDueDate":"2026-05-03","streetAddress":"22 Test Street","city":"Boston",
 "phone":"private contact","units":[{"count":3,"bedrooms":0,"price":1467,"priceRate":"monthly","amiQualification":60}]}`

func TestProjection(t *testing.T) {
	rows, err := decode(strings.NewReader("[" + example + "," + example + "]"))
	if err != nil || len(rows) != 1 {
		t.Fatalf("%+v %v", rows, err)
	}
	o := rows[0]
	if o.URL != "https://www.boston.gov/metrolist/search/housing/example/?type=rent&assignment=first" ||
		o.Listed != "2026-01-01" || *o.Deadline != "2026-05-03" || len(o.Units) != 1 || *o.Units[0].Bedrooms != 0 ||
		*o.Units[0].MonthlyCents != 146700 || *o.Units[0].AMI != 60 {
		t.Fatalf("%+v", o)
	}
	encoded, _ := json.Marshal(o)
	if strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), "count") {
		t.Fatal(string(encoded))
	}
}

func TestEligibility(t *testing.T) {
	for from, to := range map[string]string{
		`"rent"`: `"sale"`, `"first"`: `"unknown"`, "true": "null", "123-r-f": "123-r-w",
		`"example"`: `"../../private"`, "22 Test Street": "Test Street", "2026-05-03": "2025-12-31",
		"monthly": "once", "2026-01-01": "not-a-date",
	} {
		rows, err := decode(strings.NewReader("[" + strings.Replace(example, from, to, 1) + "]"))
		if err != nil || len(rows) != 0 {
			t.Fatalf("%s: %v %+v", to, err, rows)
		}
	}
	for _, bad := range []string{"[]", "null", "[{}]", "[" + example + ",", "[" + example + "," + strings.Replace(example, "1467", "1500", 1) + "]"} {
		if _, err := decode(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted invalid snapshot: %s", bad)
		}
	}
}

func TestPublisherAddressAndRestrictionFlag(t *testing.T) {
	row := strings.NewReplacer("true", "false", "22 Test Street", "22 Test Street, Boston, MA, USA").Replace(example)
	rows, err := decode(strings.NewReader("[" + row + "]"))
	if err != nil || len(rows) != 1 || rows[0].IncomeRestricted || rows[0].Address != "22 Test Street, Boston, MA, USA" {
		t.Fatal(rows, err)
	}
}
