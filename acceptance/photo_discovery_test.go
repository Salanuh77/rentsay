package acceptance_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/propertyphotos"
)

func TestPhotoPublisherBudgetAcrossClients(t *testing.T) {
	admin := testDatabase(t)
	w := world{}
	t.Cleanup(func() {
		if e := w.close(admin); e != nil {
			t.Error(e)
		}
	})
	if e := w.open(t.Context(), admin); e != nil {
		t.Fatal(e)
	}
	hits := make(chan time.Time, 4)
	// HTTPClient captures the transport at construction so these requests never
	// reach Commons. Both independent clients reserve from the same real schema.
	original := http.DefaultTransport
	http.DefaultTransport = commonsTransport(func(r *http.Request) (*http.Response, error) {
		hits <- time.Now()
		status := 200
		header := http.Header{}
		if r.URL.Query().Get("pause") == "1" {
			status = 429
			header.Set("Retry-After", "120")
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	first := propertyphotos.HTTPClient(w.pool)
	second := propertyphotos.HTTPClient(w.pool)
	http.DefaultTransport = original
	get := func(c *http.Client, path string) error {
		res, e := c.Get("https://commons.wikimedia.org/w/api.php" + path)
		if e == nil {
			res.Body.Close()
		}
		return e
	}
	done := make(chan error, 2)
	go func() { done <- get(first, "") }()
	go func() { done <- get(second, "") }()
	for i := 0; i < 2; i++ {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	start, end := <-hits, <-hits
	if end.Sub(start) < 850*time.Millisecond {
		t.Fatalf("shared budget admitted simultaneous requests: %v", end.Sub(start))
	}
	if e := get(first, "?pause=1"); e != nil {
		t.Fatal(e)
	}
	if e := get(second, ""); e == nil {
		t.Fatal("second replica ignored the shared Retry-After")
	}
	if len(hits) != 1 {
		t.Fatalf("unexpected rate-limited requests reached the publisher: %d", len(hits))
	}
}

type commonsTransport func(*http.Request) (*http.Response, error)

func (f commonsTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPhotoDiscoveryResumesAndWithdraws(t *testing.T) {
	p := testDatabase(t)
	w := world{}
	t.Cleanup(func() {
		if err := w.close(p); err != nil {
			t.Error(err)
		}
	})
	if e := w.open(t.Context(), p); e != nil {
		t.Fatal(e)
	}
	_, e := w.pool.Exec(w.ctx, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES ('photo:test','321 1ST AVE S','Minneapolis','MN','55401');
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES('MN/minneapolis-licenses','MN','minneapolis-licenses','City rental licenses','https://example.test/license','https://example.test/terms',1,true,now(),current_date,0);
 INSERT INTO source_records(source_id,external_id,property_id,hash,seen_run) SELECT 'MN/minneapolis-licenses','fixture-license',id,'abc',1 FROM properties WHERE identity_key='photo:test'`)
	if e != nil {
		t.Fatal(e)
	}
	requestCount := 0
	rejected := false
	resumed := false
	transport := commonsTransport(func(req *http.Request) (*http.Response, error) {
		requestCount++
		q := req.URL.Query()
		data := map[string]any{"batchcomplete": true}
		if q.Get("gcmtitle") == "Category:Apartment buildings in Minneapolis" {
			if q.Get("gcmcontinue") == "next" {
				if requestCount == 2 {
					return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(""))}, nil
				}
				resumed = true
			} else {
				status := "CC BY 4.0"
				if rejected {
					status = "All rights reserved"
				}
				field := func(v string) any { return map[string]string{"value": v} }
				data["query"] = map[string]any{"pages": []any{map[string]any{"title": "File:Fixture apartment exterior.jpg", "pageid": 1234, "imageinfo": []any{map[string]any{"mime": "image/jpeg", "sha1": "1234502345678901234567890123456789012345", "descriptionurl": "https://commons.wikimedia.org/wiki/File:Fixture.jpg", "thumburl": "https://thumb.wikimedia.org/wikipedia/commons/thumb/a/bc/Fixture.jpg/960px-Fixture.jpg", "extmetadata": map[string]any{"Artist": field("Test artist"), "ImageDescription": field("Apartment building at 321 First Avenue South, Minneapolis, Minnesota."), "LicenseShortName": field(status), "LicenseUrl": field("https://creativecommons.org/licenses/by/4.0")}}}}}}
				data["continue"] = map[string]string{"continue": "gcmcontinue||", "gcmcontinue": "next"}
			}
		}
		body, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	var src propertyphotos.Publisher
	for _, s := range propertyphotos.DiscoveryPublishers(w.pool) {
		if s.ID == "commons-discovery-mn-minneapolis" {
			src = s
		}
	}
	worker := propertyphotos.Worker{DB: w.pool, Client: &http.Client{Transport: transport}}
	if _, err := worker.Refresh(w.ctx, src, true); err == nil {
		t.Fatal("expected upstream failure")
	}
	if err := w.count("SELECT count(*) FROM photo_discovery_records WHERE disposition='eligible'", 1); err != nil {
		t.Fatal(err)
	}
	if err := w.count("SELECT count(*) FROM property_photos", 0); err != nil {
		t.Fatal(err)
	}
	out, err := worker.Refresh(w.ctx, src, true)
	if err != nil || out.Matched != 1 || !resumed {
		t.Fatalf("resume: %+v %v", out, err)
	}
	rejected = true
	out, err = worker.Refresh(w.ctx, src, true)
	if err != nil || out.Matched != 0 {
		t.Fatalf("changed source: %+v %v", out, err)
	}
	if err := w.count("SELECT count(*) FROM property_photos WHERE withdrawn_at IS NOT NULL", 1); err != nil {
		t.Fatal(err)
	}
}
