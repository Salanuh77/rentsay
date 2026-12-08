package registry

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"strings"
	"sync"
	"unicode"
)

//go:embed regional/states/*.json regional/local/*/*.json
var researchFiles embed.FS

// Candidate exposes catalog metadata only. Discovery records never enter the ingestion queue.
type Candidate struct {
	Title        string `json:"title"`
	Locality     string `json:"locality"`
	Purpose      string `json:"purpose"`
	Clearance    string `json:"clearance"`
	PublisherURL string `json:"publisher_url"`
	TermsURL     string `json:"terms_url,omitempty"`
	Checked      string `json:"checked"`
}
type regionalEntry struct {
	State, Title, Endpoint, Checked string
	Area                            string `json:"catalog_area"`
	Layer                           string `json:"catalog_layer"`
	Status                          string `json:"ingestion_status"`
	Purpose                         string `json:"intended_use"`
	Coverage                        struct {
		City, County string
		Census       struct{ Name string } `json:"US Census"`
	} `json:"catalog_coverage"`
	Reuse struct {
		Clearance string
		Terms     string `json:"terms_url"`
	}
}

func publicURL(s string) bool {
	u, e := url.ParseRequestURI(s)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}
func localityOf(r regionalEntry) string {
	if r.Layer == "state" {
		return "Statewide"
	}
	if r.Coverage.Census.Name != "" {
		return r.Coverage.Census.Name
	}
	s := r.Coverage.City
	if s == "" {
		s = r.Coverage.County
		if s != "" && (r.Layer == "county" || r.Layer == "parish") {
			s += " " + r.Layer
		}
	}
	if s == "" {
		s = strings.ReplaceAll(r.Area, "_", " ")
	}
	words := strings.Fields(s)
	for i, word := range words {
		chars := []rune(word)
		chars[0] = unicode.ToUpper(chars[0])
		words[i] = string(chars)
	}
	return strings.Join(words, " ")
}

var catalogResearch = sync.OnceValues(func() (map[string][]Candidate, error) {
	result := map[string][]Candidate{}
	for _, glob := range []string{"regional/states/*.json", "regional/local/*/*.json"} {
		paths, e := fs.Glob(researchFiles, glob)
		if e != nil {
			return nil, e
		}
		for _, path := range paths {
			b, e := researchFiles.ReadFile(path)
			if e != nil {
				return nil, e
			}
			var r regionalEntry
			if e = json.Unmarshal(b, &r); e != nil {
				return nil, fmt.Errorf("%s: %w", path, e)
			}
			if r.Status != "discovery-only" {
				continue
			}
			link := r.Endpoint
			if !publicURL(link) || len(r.State) != 2 || r.Title == "" {
				return nil, fmt.Errorf("invalid regional source metadata at %s", path)
			}
			terms := r.Reuse.Terms
			if !publicURL(terms) {
				terms = ""
			}
			result[r.State] = append(result[r.State], Candidate{Title: r.Title, Locality: localityOf(r), Purpose: r.Purpose, Clearance: r.Reuse.Clearance, PublisherURL: link, TermsURL: terms, Checked: r.Checked})
		}
	}
	for _, items := range result {
		sort.Slice(items, func(i, j int) bool {
			if items[i].Locality == items[j].Locality {
				return items[i].Title < items[j].Title
			}
			if items[i].Locality == "Statewide" {
				return true
			}
			if items[j].Locality == "Statewide" {
				return false
			}
			return items[i].Locality < items[j].Locality
		})
	}
	return result, nil
})

func ResearchByState(state string) ([]Candidate, bool, error) {
	catalog, e := catalogResearch()
	if e != nil {
		return nil, false, e
	}
	items, ok := catalog[strings.ToUpper(state)]
	return items, ok, nil
}
