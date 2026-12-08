package registry

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNationwideSourceCoverage(t *testing.T) {
	sources, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	states := map[string]bool{}
	for _, s := range sources {
		if ids[s.ID()] {
			t.Errorf("duplicate geographic scope %s", s.ID())
		}
		ids[s.ID()] = true
		states[s.State] = true
		if s.UpstreamRecords < 0 || s.Definition.External == "" || s.Definition.Namespace == "" || s.Where == "" || s.Definition.Title == "" {
			t.Errorf("incomplete mapping for %s", s.ID())
		}
		for _, entry := range []string{s.PublisherItem, s.Definition.URL} {
			u, e := url.ParseRequestURI(entry)
			if e != nil || u.Scheme != "https" || u.Host == "" {
				t.Errorf("invalid publisher link for %s: %s", s.ID(), entry)
			}
		}
		if _, err := time.Parse(time.DateOnly, s.Checked); err != nil {
			t.Errorf("%s coverage check: %v", s.ID(), err)
		}
		if _, err := time.Parse(time.RFC3339, s.PublisherModified); err != nil {
			t.Errorf("%s modified time: %v", s.ID(), err)
		}
	}
	for _, state := range strings.Fields("AK AL AR AZ CA CO CT DE FL GA HI IA ID IL IN KS KY LA MA MD ME MI MN MO MS MT NC ND NE NH NJ NM NV NY OH OK OR PA RI SC SD TN TX UT VA VT WA WI WV WY") {
		if !states[state] {
			t.Errorf("missing coverage metadata for %s", state)
		}
	}
}
