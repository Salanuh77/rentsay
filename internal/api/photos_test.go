package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Salanuh77/landlord-atlas/internal/propertyphotos"
	"github.com/jackc/pgx/v5"
)

func TestPropertyPhotosRefreshAndDiscovery(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES
 ('a','101 Main St','Baltimore','MD','21201'),('b','101 Main St','Portland','OR','97201'),('c','101 Main St','Baltimore','MD','21209');
 INSERT INTO landlords(identity_key,name,kind) VALUES('owner','Test Owner','individual');
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES('s','MD','test','test','test','test',3,true,now(),current_date,1);
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence) VALUES(1,1,'s','a','owner','documented',1),(1,2,'s','b','owner','documented',1);`)
	h := New(p, Config{})
	w := propertyphotos.Worker{DB: p}
	base := propertyphotos.Candidate{Key: "1", Address: "101 MAIN ST", City: "Baltimore", State: "MD", ZIP: "21201", URL: "https://media.example.org/photo.jpg", SourceURL: "https://example.org/file/1", AddressEvidenceURL: "https://example.org/license/123", License: "CC BY 4.0", LicenseURL: "https://creativecommons.org/licenses/by/4.0/", Attribution: "Test photographer", Caption: "Exterior of 101 Main St"}
	ambiguous := base
	ambiguous.Key, ambiguous.ZIP = "ambiguous", ""
	wrongCity := base
	wrongCity.Key, wrongCity.City = "wrong city", "Portland"
	wrongKey := base
	wrongKey.Key, wrongKey.PropertyKey = "wrong identity", "b"
	items := []propertyphotos.Candidate{base, ambiguous, wrongCity, wrongKey}
	var upstreamErr error
	source := propertyphotos.Publisher{ID: "fixture", Fetch: func(context.Context, *http.Client) ([]propertyphotos.Candidate, error) { return items, upstreamErr }}
	refresh := func(force bool, want int) {
		t.Helper()
		got, err := w.Refresh(ctx, source, force)
		if err != nil || !got.Ran || got.Matched != want || got.Candidates != len(items) {
			t.Fatalf("refresh = %+v, %v", got, err)
		}
	}
	images := func(id string) []any { return fetchFixture(t, h, "/api/properties/"+id)["photos"].([]any) }
	refresh(false, 1)
	if got, err := w.Refresh(ctx, source, false); err != nil || got.Ran {
		t.Fatalf("duplicate scheduled refresh: %+v %v", got, err)
	}
	saved := images("1")[0].(map[string]any)
	if saved["attribution"] != base.Attribution || saved["license_url"] != base.LicenseURL || saved["address_evidence_url"] != base.AddressEvidenceURL || len(images("2")) != 0 || len(images("3")) != 0 {
		t.Fatalf("wrong public photo match: %v", saved)
	}
	portfolio := fetchFixture(t, h, "/api/landlords/1")["properties"].([]any)
	if len(portfolio[0].(map[string]any)["photos"].([]any)) != 1 || len(portfolio[1].(map[string]any)["photos"].([]any)) != 0 {
		t.Fatal("portfolio photos came from another address")
	}
	gallery := fetchFixture(t, h, "/api/properties?has_photo=1&limit=3")["items"].([]any)
	if len(gallery) != 1 || gallery[0].(map[string]any)["id"] != float64(1) {
		t.Fatalf("gallery = %v", gallery)
	}
	if filtered := fetchFixture(t, h, "/api/properties?has_photo=1&state=OR")["items"].([]any); len(filtered) != 0 {
		t.Fatalf("wrong gallery jurisdiction: %v", filtered)
	}
	refresh(true, 1)
	if images("1")[0].(map[string]any)["id"] != saved["id"] {
		t.Fatal("repeat import changed photo identity")
	}
	upstreamErr = errors.New("upstream incomplete")
	if _, err := w.Refresh(ctx, source, true); err == nil || len(images("1")) != 1 {
		t.Fatal("failed refresh discarded a verified photo")
	}
	upstreamErr = nil
	bad := base
	bad.LicenseURL = ""
	items = []propertyphotos.Candidate{bad}
	if _, err := w.Refresh(ctx, source, true); err == nil || len(images("1")) != 1 {
		t.Fatal("incomplete photo metadata replaced a verified snapshot")
	}
	sqlFixture(t, p, "UPDATE properties SET address='105 Main St' WHERE id=1")
	if len(images("1")) != 0 {
		t.Fatal("address correction displayed photo from previous address")
	}
	sqlFixture(t, p, "UPDATE properties SET address='101 Main St' WHERE id=1")
	items = nil
	refresh(true, 0)
	if len(images("1")) != 0 {
		t.Fatal("withdrawn image still public")
	}
	// A forced administrative refresh and the scheduled worker share one lease.
	entered, release := make(chan struct{}), make(chan struct{})
	blocked := propertyphotos.Publisher{ID: "leased", Fetch: func(context.Context, *http.Client) ([]propertyphotos.Candidate, error) {
		close(entered)
		<-release
		return []propertyphotos.Candidate{base}, nil
	}}
	completed := make(chan error, 1)
	go func() { _, err := w.Refresh(ctx, blocked, false); completed <- err }()
	select {
	case <-entered:
	case err := <-completed:
		t.Fatalf("worker exited before obtaining its lease: %v", err)
	}
	overlap, overlapErr := w.Refresh(ctx, blocked, true)
	close(release)
	if err := <-completed; err != nil || overlapErr != nil || overlap.Ran {
		t.Fatalf("overlapping refreshes: %v %+v %v", err, overlap, overlapErr)
	}
}

func TestDeploymentPhotoGrants(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var schema string
	var canCreate bool
	if err = tx.QueryRow(ctx, "SELECT current_schema(),rolsuper OR rolcreaterole FROM pg_roles WHERE rolname=current_user").Scan(&schema, &canCreate); err != nil {
		t.Fatal(err)
	}
	if !canCreate {
		t.Skip("verifying deployment grants requires a test database administrator")
	}
	apiRole := "pa_" + strings.TrimPrefix(schema, "atlas_api_")
	workerRole := "pw_" + strings.TrimPrefix(schema, "atlas_api_")
	quote := func(name string) string { return pgx.Identifier{name}.Sanitize() }
	_, err = tx.Exec(ctx, "CREATE ROLE "+quote(apiRole)+"; CREATE ROLE "+quote(workerRole))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../deploy/grants.sql")
	if err != nil {
		t.Fatal(err)
	}
	grants := strings.NewReplacer("atlas_api", quote(apiRole), "atlas_worker", quote(workerRole), "IN SCHEMA public", "IN SCHEMA "+quote(schema)).Replace(string(raw))
	if _, err = tx.Exec(ctx, grants); err != nil {
		t.Fatal(err)
	}
	var apiRead, apiWrite, apiSync, workerInsert, workerUpdate, workerLease, workerSeq bool
	err = tx.QueryRow(ctx, `SELECT has_table_privilege($1,'property_photos','SELECT'),has_table_privilege($1,'property_photos','INSERT'),has_table_privilege($1,'property_photo_sync','SELECT'),
 has_table_privilege($2,'property_photos','INSERT'),has_table_privilege($2,'property_photos','UPDATE'),has_table_privilege($2,'property_photo_sync','UPDATE'),has_sequence_privilege($2,'property_photos_id_seq','USAGE')`, apiRole, workerRole).Scan(&apiRead, &apiWrite, &apiSync, &workerInsert, &workerUpdate, &workerLease, &workerSeq)
	if err != nil || !apiRead || apiWrite || apiSync || !workerInsert || !workerUpdate || !workerLease || !workerSeq {
		t.Fatalf("public photo and worker grants incorrect: %v %v %v %v %v %v %v %v", err, apiRead, apiWrite, apiSync, workerInsert, workerUpdate, workerLease, workerSeq)
	}
}
