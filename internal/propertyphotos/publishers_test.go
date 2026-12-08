package propertyphotos

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestReviewedCommonsMetadata(t *testing.T) {
	b, e := os.ReadFile("testdata/commons-ogden.json")
	if e != nil {
		t.Fatal(e)
	}
	var seeds []commonsSeed
	file, e := manifests.ReadFile("seeds/mn.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(file, &seeds); e != nil {
		t.Fatal(e)
	}
	seed := seeds[0]
	for _, tc := range []struct {
		name          string
		before, after string
		want          int
		fail          bool
	}{
		{"attributed exterior", "", "", 1, false},
		{"changed photograph", seed.SHA1, strings.Repeat("a", 40), 0, false},
		{"noncommercial license", "CC BY-SA 4.0", "CC BY-NC 4.0", 0, false},
		{"mismatched rights URL", "/licenses/by-sa/4.0", "/licenses/by-nc/4.0", 0, false},
		{"untrusted thumbnail", "thumb.wikimedia.org", "unknown.example", 0, false},
		{"missing title", "File:Ogden Apartment Hotel 2018.jpg", "File:Elsewhere.jpg", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := string(b)
			if tc.before != "" {
				body = strings.ReplaceAll(body, tc.before, tc.after)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("titles") != seed.File || r.Header.Get("User-Agent") != agent {
					t.Error("bad publisher request")
				}
				w.Write([]byte(body))
			}))
			defer server.Close()
			got, err := loadCommons(context.Background(), server.Client(), server.URL, []commonsSeed{seed})
			if (err != nil) != tc.fail || len(got) != tc.want {
				t.Fatalf("got %d candidates, err=%v", len(got), err)
			}
			if len(got) > 0 {
				c := got[0]
				if !c.valid() || c.Attribution != "McGhiever" || c.License != "CC BY-SA 4.0" || c.AddressEvidenceURL == "" || strings.Contains(c.URL, "utm_") {
					t.Fatalf("invalid publication: %+v", c)
				}
			}
		})
	}
}
func TestCreativeCommonsRights(t *testing.T) {
	if got, ok := creativeCommons("CC0", "http://creativecommons.org/publicdomain/zero/1.0/deed.en"); !ok || got != "https://creativecommons.org/publicdomain/zero/1.0/" {
		t.Fatal("localized CC0 deed did not canonicalize")
	}
	for _, v := range []struct {
		name, url string
		ok        bool
	}{
		{"CC BY 2.0", "https://creativecommons.org/licenses/by/2.0", true}, {"CC0", "https://creativecommons.org/publicdomain/zero/1.0/", true},
		{"CC BY 3.0", "https://creativecommons.org/licenses/by-nc/3.0", false}, {"CC BY-SA 4.0", "https://example.org/licenses/by-sa/4.0", false},
		{"CC BY 4.0", "https://creativecommons.org/licenses/by/4.0/legalcode", false}, {"Public domain", "https://creativecommons.org/publicdomain/mark/1.0", false},
	} {
		if _, ok := creativeCommons(v.name, v.url); ok != v.ok {
			t.Errorf("%q %q: %t", v.name, v.url, ok)
		}
	}
}
