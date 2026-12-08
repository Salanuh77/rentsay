package registry

import (
	"testing"
	"time"
)

func TestStateResearchIsScopedAndLinkable(t *testing.T) {
	sources, e := Load()
	if e != nil {
		t.Fatal(e)
	}
	states := map[string]bool{}
	for _, source := range sources {
		states[source.State] = true
	}
	for state := range states {
		items, ok, e := ResearchByState(state)
		if e != nil || !ok || len(items) == 0 {
			t.Fatalf("%s missing research: %v", state, e)
		}
		for _, v := range items {
			if v.Locality == "" || v.Purpose == "" || v.Clearance == "" || !publicURL(v.PublisherURL) {
				t.Fatalf("incomplete regional metadata for %s", state)
			}
			if _, e := time.Parse(time.DateOnly, v.Checked); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, ok, e := ResearchByState("ZZ"); e != nil || ok {
		t.Fatalf("unexpected unknown state result: ok=%v err=%v", ok, e)
	}
	md, _, _ := ResearchByState("md")
	for _, v := range md {
		if v.Locality == "Baltimore County" && v.Purpose == "parcel matching" {
			return
		}
	}
	t.Fatal("missing local geography for Maryland")
}
