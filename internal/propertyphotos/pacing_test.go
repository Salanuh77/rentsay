package propertyphotos

import (
	"net/http"
	"testing"
	"time"
)

func TestCommonsRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for _, v := range []struct {
		raw  string
		want time.Duration
	}{{"90", 90 * time.Second}, {now.Add(2 * time.Hour).Format(http.TimeFormat), 2 * time.Hour}, {"", time.Minute}, {"-1", time.Minute}, {"99999999", 7 * 24 * time.Hour}} {
		if got := retryDelay(v.raw, now); got != v.want {
			t.Errorf("retry %q: %v", v.raw, got)
		}
	}
}
func TestVerifiedCityAndStateScopes(t *testing.T) {
	cities, e := registeredCities()
	if e != nil {
		t.Fatal(e)
	}
	scopes := map[string]bool{}
	states := map[string]bool{}
	for _, c := range cities {
		if len(c.categories) == 0 || len(c.state) != 2 || (c.city == "" && c.stateName == "") || scopes[c.publisher()] {
			t.Fatalf("invalid catalog: %+v", c)
		}
		scopes[c.publisher()] = true
		states[c.state] = true
	}
	if len(states) != 50 {
		t.Fatalf("verified source registrations in %d states", len(states))
	}
}
