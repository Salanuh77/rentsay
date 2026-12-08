package acceptance_test

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed testdata/portfolio.sql
var portfolioSQL string

const alias = "quiet_renter"
const password = "fixture-only-Passphrase42"
const moderatorToken = "test-only-moderator"

type world struct {
	schema                                           string
	ctx                                              context.Context
	pool                                             *pgxpool.Pool
	server                                           *httptest.Server
	client                                           *http.Client
	response                                         map[string]any
	status                                           int
	maryland, oregon, mdProperty, orProperty, review int64
	pageIDs                                          []int64
}

func TestTenantJourneys(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "")
	admin := testDatabase(t)
	initialize := func(sc *godog.ScenarioContext) {
		var w world
		sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) { return ctx, w.open(ctx, admin) })
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			return ctx, w.close(admin)
		})
		w.discoverySteps(sc)
		w.albumSteps(sc)
		w.tenantPhotoSteps(sc)
		w.censusSteps(sc)
		w.reviewSteps(sc)
		w.contributionSteps(sc)
		w.propertyScoreSteps(sc)
		w.partnerListingSteps(sc)
		w.partnerListingSteps(sc)
		w.sponsorshipSteps(sc)
		w.accountSteps(sc)
		w.verificationSteps(sc)
		w.ingestionSteps(sc)
		w.identitySteps(sc)
		w.moderationSteps(sc)
	}
	suite := godog.TestSuite{Name: "tenant-journeys", ScenarioInitializer: initialize, Options: &godog.Options{Format: "pretty", Paths: []string{"features"}, TestingT: t, Strict: true, NoColors: true}}
	if suite.Run() != 0 {
		t.Fail()
	}
}

func (w *world) fixture() error {
	if _, e := w.pool.Exec(w.ctx, portfolioSQL); e != nil {
		return e
	}
	return w.pool.QueryRow(w.ctx, `SELECT
 (SELECT id FROM landlords WHERE identity_key='fixture:md'), (SELECT id FROM landlords WHERE identity_key='fixture:or'),
 (SELECT id FROM properties WHERE identity_key='fixture:md'), (SELECT id FROM properties WHERE identity_key='fixture:or')`).Scan(&w.maryland, &w.oregon, &w.mdProperty, &w.orProperty)
}
func (w *world) call(method, path string, body any, moderator bool) error {
	var input io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		input = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(w.ctx, method, w.server.URL+"/api"+path, input)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", w.server.URL)
	}
	if moderator {
		req.Header.Set("Authorization", "Bearer "+moderatorToken)
	}
	res, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	w.status = res.StatusCode
	w.response = map[string]any{}
	if res.StatusCode == http.StatusNoContent {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	if err = json.Unmarshal(b, &w.response); err != nil {
		return fmt.Errorf("HTTP %d did not return JSON: %w", res.StatusCode, err)
	}
	return nil
}
func (w *world) expect(status int) error {
	if w.status != status {
		return fmt.Errorf("expected HTTP %d, received %d: %v", status, w.status, w.response)
	}
	return nil
}
func (w *world) ok() error {
	if w.status < 200 || w.status >= 300 {
		return fmt.Errorf("HTTP %d: %v", w.status, w.response)
	}
	return nil
}
func (w *world) list(key string) ([]map[string]any, error) {
	if e := w.ok(); e != nil {
		return nil, e
	}
	items, ok := w.response[key].([]any)
	if !ok {
		return nil, fmt.Errorf("%s should be an array, got %T", key, w.response[key])
	}
	rows := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		row, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid item in %s", key)
		}
		rows = append(rows, row)
	}
	return rows, nil
}
func number(v any) (int64, bool) {
	n, ok := v.(float64)
	if !ok || float64(int64(n)) != n {
		return 0, false
	}
	return int64(n), true
}
func (w *world) profile(id int64) error {
	return w.call("GET", fmt.Sprintf("/landlords/%d", id), nil, false)
}
func (w *world) search(q, state string) error {
	params := url.Values{"q": {q}}
	if state != "" {
		params.Set("state", state)
	}
	return w.call("GET", "/landlords?"+params.Encode(), nil, false)
}
func (w *world) count(query string, want int) error {
	var n int
	if err := w.pool.QueryRow(w.ctx, query).Scan(&n); err != nil {
		return err
	}
	if n != want {
		return fmt.Errorf("database count %d, expected %d", n, want)
	}
	return nil
}
func (w *world) loginOrRegister(action string) error {
	if e := w.call("POST", "/auth/"+action, map[string]string{"handle": alias, "password": password}, false); e != nil {
		return e
	}
	return w.ok()
}
func (w *world) unrated() error {
	rows, e := w.list("reviews")
	if e != nil {
		return e
	}
	avg, present := w.response["rating"]
	if v, ok := number(w.response["review_count"]); !ok || v != 0 || avg != nil || !present || len(rows) != 0 {
		return fmt.Errorf("unexpected unrated profile: count=%v average=%v reviews=%d", w.response["review_count"], avg, len(rows))
	}
	return nil
}
func forbiddenFields(v any) error {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if e := forbiddenFields(item); e != nil {
				return e
			}
		}
	case map[string]any:
		for k, value := range x {
			switch strings.ToLower(k) {
			case "start_month", "end_month", "account_id", "password", "password_hash", "private_object_key", "digest", "session", "email":
				return errors.New("private field in public response: " + k)
			}
			if e := forbiddenFields(value); e != nil {
				return e
			}
		}
	}
	return nil
}
