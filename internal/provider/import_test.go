package provider

import "testing"

func TestValidate(t *testing.T) {
	base := Entry{Type: "listing", ID: "L1", Property: "test:1", Date: "2026-12-07", URL: "https://example.org/listing"}
	cases := []struct {
		name   string
		change func(*Entry)
		valid  bool
	}{
		{"listing", func(*Entry) {}, true}, {"insecure listing", func(r *Entry) { r.URL = "http://example.org" }, false}, {"credentials in link", func(r *Entry) { r.URL = "https://user@example.org" }, false}, {"invalid date", func(r *Entry) { r.Date = "2025-02-29" }, false}, {"unlinked", func(r *Entry) { r.Property = "" }, false}, {"violation", func(r *Entry) { r.Type = "violation"; r.Description = "Broken handrail" }, true}, {"empty violation", func(r *Entry) { r.Type = "violation" }, false}, {"registration", func(r *Entry) { r.Type = "registration" }, true}, {"unknown type", func(r *Entry) { r.Type = "owner" }, false}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := base
			tc.change(&r)
			if (validate(r) == nil) != tc.valid {
				t.Fatal("incorrect validation")
			}
		})
	}
}
