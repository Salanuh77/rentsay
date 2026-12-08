package acceptance_test

import (
	"bytes"
	"context"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/internal/privateobjects"
	"github.com/minio/minio-go/v7"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Uses a throwaway PostgreSQL schema and an explicitly enabled private S3 test bucket.
func TestTenantPhotoPrivateStore(t *testing.T) {
	if os.Getenv("TEST_S3_EVIDENCE") != "1" {
		t.Skip("enable private test bucket with TEST_S3_EVIDENCE=1")
	}
	pool := testDatabase(t)
	var w world
	if e := w.open(t.Context(), pool); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := w.close(pool); e != nil {
			t.Error(e)
		}
	})
	if e := w.fixture(); e != nil {
		t.Fatal(e)
	}
	bucket := privateobjects.Configured()
	if bucket == nil {
		t.Fatal("missing private test bucket")
	}
	call := func(client *world, method, path string, body any, staff bool, want int) {
		t.Helper()
		if e := client.call(method, path, body, staff); e != nil {
			t.Fatal(e)
		}
		if e := client.expect(want); e != nil {
			t.Fatal(e)
		}
	}
	seed := new(bytes.Buffer)
	if e := png.Encode(seed, image.NewGray(image.Rect(0, 0, 8, 5))); e != nil {
		t.Fatal(e)
	}
	data := map[string]any{"rights": true, "caption": "Common stairs", "bytes": seed.Len(), "content_type": "image/png"}
	path := fmt.Sprintf("/properties/%d/tenant-photos", w.mdProperty)
	call(&w, "POST", path, data, false, 401)
	if e := w.loginOrRegister("register"); e != nil {
		t.Fatal(e)
	}
	if e := w.submit(w.reviewPayload()); e != nil {
		t.Fatal(e)
	}
	other := w
	jar, _ := cookiejar.New(nil)
	other.client = &http.Client{Jar: jar}
	call(&other, "POST", "/auth/register", map[string]string{"handle": "different_renter", "password": password}, false, 201)
	data["review_id"] = w.review
	call(&other, "POST", path, data, false, 404)
	call(&w, "POST", fmt.Sprintf("/properties/%d/tenant-photos", w.orProperty), data, false, 404)
	data["rights"] = false
	call(&w, "POST", path, data, false, 422)
	data["rights"] = true
	call(&w, "POST", path, data, false, 201)
	intent := w.response["upload_url"].(string)
	n, _ := number(w.response["id"])
	photo := fmt.Sprintf("/tenant-photos/%d", n)
	if !strings.HasPrefix(intent, "/tenant-upload/"+bucket.Name+"/photo-inbox/") {
		t.Fatal("unexpected upload scope")
	}
	u, e := url.Parse(strings.TrimPrefix(intent, "/tenant-upload"))
	if e != nil || u.Query().Get("X-Amz-Expires") != "300" || u.Query().Get("X-Amz-SignedHeaders") != "content-type;host" {
		t.Fatal("missing signature constraints")
	}
	var raw, display string
	if e = w.pool.QueryRow(w.ctx, "SELECT raw_key,display_key FROM tenant_photos WHERE id=$1", n).Scan(&raw, &display); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, key := range []string{raw, display} {
			if e := bucket.Client.RemoveObject(ctx, bucket.Name, key, minio.RemoveObjectOptions{}); e != nil {
				t.Error("test object cleanup failed")
			}
		}
	})
	scheme := "https"
	if os.Getenv("S3_TLS") == "false" {
		scheme = "http"
	}
	put, e := http.NewRequestWithContext(t.Context(), "PUT", scheme+"://"+os.Getenv("S3_ENDPOINT")+u.RequestURI(), bytes.NewReader(seed.Bytes()))
	if e != nil {
		t.Fatal("unable to construct signed PUT")
	}
	put.Header.Set("Content-Type", "image/png")
	res, e := http.DefaultClient.Do(put)
	if e != nil {
		t.Fatal("private storage PUT failed")
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("signed PUT returned HTTP %d", res.StatusCode)
	}
	call(&other, "POST", photo+"/complete", map[string]any{}, false, 404)
	call(&w, "POST", photo+"/complete", map[string]any{}, false, 200)
	call(&w, "POST", photo+"/complete", map[string]any{}, false, 200)
	call(&w, "GET", "/admin/tenant-photos", nil, false, 403)
	call(&w, "GET", "/admin/tenant-photos", nil, true, 200)
	checkImage := func(staff bool, want int) {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), "GET", w.server.URL+"/api"+photo+"/image", nil)
		if staff {
			req.Header.Set("Authorization", "Bearer "+moderatorToken)
		}
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		if r.StatusCode != want {
			t.Fatalf("image returned %d, want %d", r.StatusCode, want)
		}
		if want == 200 {
			b, _ := io.ReadAll(r.Body)
			if !bytes.HasPrefix(b, []byte{0xff, 0xd8}) || r.Header.Get("Content-Type") != "image/jpeg" || !strings.Contains(r.Header.Get("Cache-Control"), "no-store") {
				t.Fatal("expected a sanitized JPEG with no-store")
			}
		}
	}
	checkImage(false, 404)
	checkImage(true, 200)
	call(&w, "PATCH", fmt.Sprintf("/admin/tenant-photos/%d", n), map[string]string{"status": "approved", "reason": "Safe rental exterior image."}, true, 200)
	checkImage(false, 404)
	if e = w.moderate("published", true); e != nil {
		t.Fatal(e)
	}
	checkImage(false, 200)
	call(&other, "DELETE", photo, map[string]any{}, false, 404)
	call(&w, "DELETE", photo, map[string]any{}, false, 200)
	checkImage(false, 404)
	checkImage(true, 404)
	ok, e := bucket.Sweep(w.ctx, w.pool)
	if e != nil || !ok {
		t.Fatal("processed removal was not swept")
	}
	_, e = bucket.Client.StatObject(w.ctx, bucket.Name, display, minio.StatObjectOptions{})
	if minio.ToErrorResponse(e).StatusCode != 404 {
		t.Fatal("removed derivative still exists in private storage")
	}
}
