package acceptance_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/privateobjects"
	"github.com/minio/minio-go/v7"
)

// TestPrivateEvidenceStorage exercises an explicitly configured private S3 bucket.
// It uses a new test schema and removes only the opaque object created by this test.
func TestPrivateEvidenceStorage(t *testing.T) {
	if os.Getenv("TEST_S3_EVIDENCE") != "1" {
		t.Skip("Set TEST_S3_EVIDENCE=1 and configure a private S3 test bucket")
	}
	endpoint, bucket := os.Getenv("S3_ENDPOINT"), os.Getenv("S3_BUCKET")
	if endpoint == "" || bucket == "" || os.Getenv("S3_ACCESS_KEY") == "" || os.Getenv("S3_SECRET_KEY") == "" {
		t.Fatal("Complete the S3 connection settings before running the evidence test")
	}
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
	store := privateobjects.Configured()
	if store == nil {
		t.Fatal("Unable to construct the private object storage client")
	}
	signed := store.Client
	var e error
	if e = w.fixture(); e != nil {
		t.Fatal(e)
	}
	if e = w.loginOrRegister("register"); e != nil {
		t.Fatal(e)
	}
	if e = w.submit(w.reviewPayload()); e != nil {
		t.Fatal(e)
	}
	if e = w.expect(201); e != nil {
		t.Fatal(e)
	}
	if e = w.moderate("published", true); e != nil {
		t.Fatal(e)
	}
	if e = w.ok(); e != nil {
		t.Fatal(e)
	}
	pdf := []byte("%PDF-1.7\n% redacted synthetic tenancy evidence\n%%EOF")
	uploadURL := fmt.Sprintf("%s/api/reviews/%d/evidence", w.server.URL, w.review)
	documentURL := fmt.Sprintf("%s/api/admin/evidence/%d", w.server.URL, w.review)
	anon := &http.Client{Timeout: 5 * time.Second}
	defer anon.CloseIdleConnections()
	request := func(client *http.Client, method, u string, body []byte, staff bool, expected int) ([]byte, http.Header) {
		t.Helper()
		req, e := http.NewRequestWithContext(t.Context(), method, u, bytes.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/pdf")
			req.Header.Set("Origin", w.server.URL)
		}
		if staff {
			req.Header.Set("Authorization", "Bearer "+moderatorToken)
		}
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		data, e := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != expected {
			t.Fatalf("%s expected HTTP %d, received %d (%s)", method, expected, res.StatusCode, res.Status)
		}
		return data, res.Header
	}
	request(anon, "POST", uploadURL, pdf, false, 401)
	other := w
	jar, e := cookiejar.New(nil)
	if e != nil {
		t.Fatal(e)
	}
	other.client = &http.Client{Timeout: 5 * time.Second, Jar: jar}
	defer other.client.CloseIdleConnections()
	if e = other.call("POST", "/auth/register", map[string]string{"handle": "other_renter", "password": password}, false); e != nil {
		t.Fatal(e)
	}
	if e = other.ok(); e != nil {
		t.Fatal(e)
	}
	request(other.client, "POST", uploadURL, pdf, false, 404)
	request(w.client, "POST", uploadURL, []byte("unrecognized document"), false, 422)
	request(w.client, "POST", uploadURL, pdf, false, 201)
	var key string
	if e = w.pool.QueryRow(w.ctx, "SELECT private_object_key FROM verification_records WHERE review_id=$1", w.review).Scan(&key); e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(key, "tenancy/") || !strings.HasSuffix(key, ".pdf") {
		t.Fatal("expected server-generated private evidence key")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if e := signed.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); e != nil {
			t.Errorf("clean up synthetic evidence: %v", e)
		}
	})
	request(w.client, "POST", uploadURL, pdf, false, 409)
	stat, e := signed.StatObject(t.Context(), bucket, key, minio.StatObjectOptions{})
	if e != nil {
		t.Fatal(e)
	}
	if stat.Size != int64(len(pdf)) {
		t.Fatal("unexpected stored object size")
	}
	scheme := "https"
	if os.Getenv("S3_TLS") == "false" {
		scheme = "http"
	}
	request(anon, "GET", scheme+"://"+endpoint+"/"+bucket+"/"+key, nil, false, 403)
	request(anon, "GET", documentURL, nil, false, 403)
	request(w.client, "GET", documentURL, nil, false, 403)
	content, headers := request(anon, "GET", documentURL, nil, true, 200)
	if !bytes.Equal(content, pdf) || !strings.Contains(headers.Get("Content-Disposition"), "attachment") || !strings.Contains(headers.Get("Cache-Control"), "no-store") {
		t.Fatal("staff download must preserve the document and prevent public caching")
	}
	assertBadge := func(want bool) {
		t.Helper()
		if e := w.profile(w.maryland); e != nil {
			t.Fatal(e)
		}
		r, e := w.onePublicReview()
		if e != nil {
			t.Fatal(e)
		}
		if r["verified"] != want {
			t.Errorf("verified=%v, expected %v", r["verified"], want)
		}
		if e = forbiddenFields(w.response); e != nil {
			t.Fatal(e)
		}
		if strings.Contains(fmt.Sprint(w.response), key) {
			t.Fatal("private object key in public profile")
		}
	}
	assertBadge(false)
	approval := map[string]any{"verified": true, "reason": "The redacted synthetic fixture matches the test tenancy."}
	if e = w.call("PATCH", fmt.Sprintf("/admin/evidence/%d", w.review), approval, false); e != nil {
		t.Fatal(e)
	}
	if e = w.expect(403); e != nil {
		t.Fatal(e)
	}
	if e = w.call("PATCH", fmt.Sprintf("/admin/evidence/%d", w.review), approval, true); e != nil {
		t.Fatal(e)
	}
	if e = w.ok(); e != nil {
		t.Fatal(e)
	}
	request(anon, "GET", documentURL, nil, true, 404)
	assertBadge(true)
	var queued bool
	if e = w.pool.QueryRow(w.ctx, "SELECT EXISTS(SELECT FROM evidence_cleanup WHERE object_key=$1 AND due<=now())", key).Scan(&queued); e != nil || !queued {
		t.Fatalf("Expected an eligible deletion for the classified document, queued=%v error=%v", queued, e)
	}
	worked, e := store.Sweep(t.Context(), w.pool)
	if e != nil || !worked {
		t.Fatalf("Deletion did not complete, processed=%v error=%v", worked, e)
	}
	_, e = signed.StatObject(t.Context(), bucket, key, minio.StatObjectOptions{})
	if minio.ToErrorResponse(e).StatusCode != http.StatusNotFound {
		t.Fatalf("Expected private storage to report the classified document missing, got %v", e)
	}
	if e = w.pool.QueryRow(w.ctx, "SELECT EXISTS(SELECT FROM evidence_cleanup WHERE object_key=$1)", key).Scan(&queued); e != nil || queued {
		t.Fatalf("Expected the completed deletion to leave the queue, queued=%v error=%v", queued, e)
	}
}
