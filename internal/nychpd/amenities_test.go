package nychpd

import "testing"

func TestSingleBuildingAmenityEvidence(t *testing.T) {
	for _, v := range []struct {
		buildings, class, garage string
		elevator, parking        bool
	}{
		{"1", "D4", "350", true, true}, {"1", "C6", "0", true, false}, {"1", "CM", "", false, false},
		{"1", "Q0", "-1", false, false}, {"2", "D1", "400", false, false}, {"", "D1", "400", false, false},
	} {
		e, p := parcelAmenities(v.buildings, v.class, v.garage)
		if (e != "") != v.elevator || (p != "") != v.parking {
			t.Errorf("unexpected facts for %#v: %q, %q", v, e, p)
		}
	}
}
