package acceptance_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/ingest"
	"github.com/Salanuh77/landlord-atlas/registry"
	"github.com/cucumber/godog"
)

type publisher struct {
	crossPageConflict        atomic.Bool
	server                   *httptest.Server
	source                   registry.Source
	failSecond, removeSecond atomic.Bool
	firstHits, validated     atomic.Int32
}

func (w *world) ingestionSteps(sc *godog.ScenarioContext) {
	var upstream *publisher
	sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if upstream != nil {
			upstream.server.Close()
		}
		return ctx, nil
	})
	setup := func(fail bool) error {
		var e error
		upstream, e = newPublisher()
		if e != nil {
			return e
		}
		upstream.failSecond.Store(fail)
		if _, e = w.pool.Exec(w.ctx, `INSERT INTO sources (id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES ($1,'FL','public-developments','Fixture publisher',$2,$2,2,true,now(),current_date,1)`, upstream.source.ID(), upstream.server.URL); e != nil {
			return e
		}
		_, e = w.pool.Exec(w.ctx, "INSERT INTO ingestion_jobs(source_id) VALUES($1)", upstream.source.ID())
		return e
	}
	runUntil := func(condition string) error {
		ctx, cancel := context.WithTimeout(w.ctx, 15*time.Second)
		c := ingest.NewClient()
		wr := ingest.Worker{DB: w.pool, Client: c, Sources: map[string]registry.Source{upstream.source.ID(): upstream.source}}
		stopped := make(chan struct{})
		go func() { defer close(stopped); wr.Run(ctx, 1) }()
		defer func() { cancel(); <-stopped; c.Close() }()
		ticker := time.NewTicker(30 * time.Millisecond)
		defer ticker.Stop()
		for {
			var reached bool
			err := w.pool.QueryRow(ctx, "SELECT ("+condition+") FROM ingestion_jobs WHERE source_id=$1", upstream.source.ID()).Scan(&reached)
			if err != nil {
				return fmt.Errorf("waiting for %s: %w", condition, err)
			}
			if reached {
				return nil
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("worker did not reach %s: %w", condition, ctx.Err())
			case <-ticker.C:
			}
		}
	}
	dueNow := func() error {
		_, e := w.pool.Exec(w.ctx, "UPDATE ingestion_jobs SET due=now() WHERE source_id=$1", upstream.source.ID())
		return e
	}
	sc.Step("^a publisher reuses the first property's identifier on the second page$", func() error {
		if e := setup(false); e != nil {
			return e
		}
		upstream.crossPageConflict.Store(true)
		return nil
	})
	sc.Step("^the first address remains unchanged after the identity conflict$", func() error {
		if e := w.count("SELECT count(*) FROM properties WHERE address='110 Fixture Lane'", 1); e != nil {
			return e
		}
		return w.count("SELECT count(*) FROM ingestion_jobs WHERE error LIKE '%conflicting%'", 1)
	})
	sc.Step("^a healthy two-page publisher$", func() error { return setup(false) })
	sc.Step("^a two-page publisher fails on the second page$", func() error { return setup(true) })
	sc.Step("^the worker encounters the temporary failure$", func() error { return runUntil("attempts=1 AND status='ready'") })
	sc.Step("^only the first property and its checkpoint have been committed$", func() error {
		if e := w.count("SELECT count(*) FROM properties", 1); e != nil {
			return e
		}
		return w.count("SELECT count(*) FROM ingestion_jobs WHERE cursor_id=1 AND generation=1 AND due>now() AND error IS NOT NULL", 1)
	})
	sc.Step("^the publisher recovers and the import is retried$", func() error {
		upstream.failSecond.Store(false)
		if e := dueNow(); e != nil {
			return e
		}
		return runUntil("generation=2")
	})
	sc.Step("^two properties are indexed and the next full scan is scheduled$", func() error {
		for sql, want := range map[string]int{"SELECT count(*) FROM properties": 2, "SELECT count(*) FROM source_records": 2, "SELECT count(*) FROM sources WHERE imported=2 AND last_success IS NOT NULL": 1, "SELECT count(*) FROM ingestion_jobs WHERE cursor_id=0 AND due>now() AND attempts=0 AND status='ready'": 1} {
			if e := w.count(sql, want); e != nil {
				return e
			}
		}
		return nil
	})
	sc.Step("^the successful retry did not download the first page again$", func() error {
		if upstream.firstHits.Load() != 1 {
			return fmt.Errorf("first page fetched %d times", upstream.firstHits.Load())
		}
		return nil
	})
	sc.Step("^the worker completes the import$", func() error { return runUntil("generation=2") })
	sc.Step("^the worker refreshes the unchanged source$", func() error {
		if e := dueNow(); e != nil {
			return e
		}
		return runUntil("generation=3")
	})
	sc.Step("^both cached pages were validated with the publisher$", func() error {
		if upstream.validated.Load() != 2 {
			return fmt.Errorf("expected two validated pages, got %d", upstream.validated.Load())
		}
		return nil
	})
	sc.Step("^exactly two active relationships remain$", func() error { return w.count("SELECT count(*) FROM relationships WHERE withdrawn_at IS NULL", 2) })
	sc.Step("^the publisher removes the second property before the next scan$", func() error {
		upstream.removeSecond.Store(true)
		if e := dueNow(); e != nil {
			return e
		}
		return runUntil("generation=3")
	})
	sc.Step("^the remaining property has a current association$", func() error {
		return w.count("SELECT count(*) FROM relationships WHERE external_id='FLTEST-A' AND withdrawn_at IS NULL", 1)
	})
	sc.Step("^the withdrawn property still has its historical landlord$", func() error {
		return w.count("SELECT count(*) FROM relationships r JOIN landlords l ON l.id=r.landlord_id WHERE r.external_id='FLTEST-B' AND r.withdrawn_at IS NOT NULL AND l.name='Fixture Housing Authority'", 1)
	})
	sc.Step("^the final allowed retry also fails$", func() error {
		_, e := w.pool.Exec(w.ctx, "UPDATE ingestion_jobs SET attempts=5,due=now() WHERE source_id=$1", upstream.source.ID())
		if e != nil {
			return e
		}
		return runUntil("status='dead'")
	})
	sc.Step("^the job is dead-lettered with a resumable checkpoint$", func() error {
		return w.count("SELECT count(*) FROM ingestion_jobs WHERE attempts=6 AND cursor_id=1 AND generation=1 AND error IS NOT NULL AND lease_until IS NULL AND token IS NULL", 1)
	})
}

func newPublisher() (*publisher, error) {
	sources, e := registry.Load()
	if e != nil {
		return nil, e
	}
	p := new(publisher)
	for _, s := range sources {
		if s.ID() == "FL/public-developments" {
			p.source = s
			break
		}
	}
	if p.source.State == "" {
		return nil, fmt.Errorf("Florida development adapter missing")
	}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/query" {
			http.NotFound(w, r)
			return
		}
		first := strings.Contains(r.URL.Query().Get("where"), "OBJECTID > 0")
		etag := `"page-two"`
		external := "FLTEST-B"
		object := 2
		address := "220 Test Way"
		if first {
			p.firstHits.Add(1)
			etag = `"page-one"`
			external = "FLTEST-A"
			object = 1
			address = "110 Fixture Lane"
		}
		if !first && p.crossPageConflict.Load() {
			external = "FLTEST-A"
		}
		if !first && p.failSecond.Load() {
			http.Error(w, "Fixture publisher temporarily unavailable", 503)
			return
		}
		empty := !first && p.removeSecond.Load()
		if empty {
			etag = `"page-two-updated"`
		}
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			p.validated.Add(1)
			w.WriteHeader(304)
			return
		}
		features := []map[string]any{}
		if !empty {
			features = append(features, map[string]any{"attributes": map[string]any{
				"OBJECTID": object, "DEVELOPMENT_CODE": external, "PARTICIPANT_CODE": "FLTEST", "FORMAL_PARTICIPANT_NAME": "Fixture Housing Authority", "STD_ADDR": address, "STD_CITY": "Testville", "STD_ST": "FL", "STD_ZIP5": "32000", "LAT": 28.6, "LON": -81.4,
			}})
		}
		json.NewEncoder(w).Encode(map[string]any{"features": features, "exceededTransferLimit": first})
	}))
	p.source.Definition.URL = p.server.URL
	return p, nil
}
