package ops

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"
)

const maxPhotoBytes = 5 << 20

// Limit concurrent allocations for compressed images on small pilot containers.
var photoDecoders = make(chan struct{}, 1)

func (s service) registerTenantPhotos(m *http.ServeMux) {
	m.HandleFunc("POST /api/properties/{id}/tenant-photos", wrap(s.startPhoto))
	m.HandleFunc("GET /api/properties/{id}/tenant-photos", wrap(s.listPhotos))
	m.HandleFunc("POST /api/tenant-photos/{id}/complete", wrap(s.completePhoto))
	m.HandleFunc("GET /api/tenant-photos/{id}/image", wrap(s.photoImage))
	m.HandleFunc("DELETE /api/tenant-photos/{id}", wrap(s.removePhoto))
	m.HandleFunc("GET /api/admin/tenant-photos", wrap(s.photoQueue))
	m.HandleFunc("PATCH /api/admin/tenant-photos/{id}", wrap(s.decidePhoto))
}
func (s service) photoAccount(r *http.Request) (int64, error) {
	a, e := s.api.AccountID(r)
	if e != nil {
		var problem interface{ StatusCode() int }
		if errors.As(e, &problem) {
			return 0, fault{problem.StatusCode(), e.Error()}
		}
		return 0, e
	}
	return a, nil
}
func (s service) startPhoto(w http.ResponseWriter, r *http.Request) error {
	a, e := s.photoAccount(r)
	if e != nil {
		return e
	}
	property, e := id(r)
	if e != nil {
		return e
	}
	if s.bucket == nil {
		return fault{503, "Photo storage is unavailable."}
	}
	var in struct {
		ContentType string `json:"content_type"`
		Bytes       int
		Caption     string
		Rights      bool
		ReviewID    *int64 `json:"review_id"`
	}
	if e = payload(r, &in); e != nil {
		return e
	}
	in.Caption = strings.TrimSpace(in.Caption)
	if !in.Rights || in.Caption == "" || utf8.RuneCountInString(in.Caption) > 240 || in.Bytes < 1 || in.Bytes > maxPhotoBytes || (in.ContentType != "image/jpeg" && in.ContentType != "image/png") {
		return fault{422, "Choose a JPG or PNG up to 5 MiB, add a caption and confirm your rights."}
	}
	ctx := r.Context()
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var exists bool
	if e = tx.QueryRow(ctx, "SELECT true FROM accounts WHERE id=$1 FOR UPDATE", a).Scan(&exists); e != nil {
		return e
	}
	if e = tx.QueryRow(ctx, "SELECT true FROM properties WHERE id=$1", property).Scan(&exists); e != nil {
		return e
	}
	if in.ReviewID != nil {
		if e = tx.QueryRow(ctx, "SELECT true FROM reviews WHERE id=$1 AND property_id=$2 AND account_id=$3 AND status<>'rejected'", *in.ReviewID, property, a).Scan(&exists); e != nil {
			return e
		}
	}
	var count int
	if e = tx.QueryRow(ctx, "SELECT count(*) FROM tenant_photos WHERE account_id=$1 AND created_at>now()-interval '1 day'", a).Scan(&count); e != nil {
		return e
	}
	if count >= 8 {
		return fault{429, "You can request eight photo uploads per day."}
	}
	var nonce [24]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return e
	}
	token := hex.EncodeToString(nonce[:])
	raw := "photo-inbox/" + token + ".upload"
	display := "tenant-photo-display/" + token + ".jpg"
	var n int64
	if e = tx.QueryRow(ctx, "INSERT INTO tenant_photos(account_id,property_id,review_id,raw_key,display_key,mime,expected_bytes,caption,rights_version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,1) RETURNING id", a, property, in.ReviewID, raw, display, in.ContentType, in.Bytes, in.Caption).Scan(&n); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "INSERT INTO evidence_cleanup(object_key,due) VALUES($1,now()+interval '15 minutes'),($2,now()+interval '1 day')", raw, display); e != nil {
		return e
	}
	h := http.Header{}
	h.Set("Content-Type", in.ContentType)
	u, e := s.bucket.Client.PresignHeader(ctx, http.MethodPut, s.bucket.Name, raw, 5*time.Minute, nil, h)
	if e != nil {
		return fault{503, "Photo storage is unavailable."}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 201, map[string]any{"id": n, "upload_url": "/tenant-upload" + u.RequestURI(), "content_type": in.ContentType, "expires_in": 300})
}

func sanitizePhoto(b []byte, mime string) ([]byte, error) {
	cfg, fmtName, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || (mime == "image/jpeg" && fmtName != "jpeg") || (mime == "image/png" && fmtName != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 8_000_000 {
		return nil, fault{422, "Use a valid JPG or PNG up to 4096 pixels per side and eight megapixels."}
	}
	img, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		return nil, fault{422, "The image could not be decoded."}
	}
	var out bytes.Buffer
	if e = jpeg.Encode(&out, img, &jpeg.Options{Quality: 82}); e != nil {
		return nil, e
	}
	if out.Len() > maxPhotoBytes {
		return nil, fault{422, "Choose a smaller photo."}
	}
	return out.Bytes(), nil
}
func (s service) completePhoto(w http.ResponseWriter, r *http.Request) error {
	a, e := s.photoAccount(r)
	if e != nil {
		return e
	}
	n, e := id(r)
	if e != nil {
		return e
	}
	if s.bucket == nil {
		return fault{503, "Photo storage is unavailable."}
	}
	select {
	case photoDecoders <- struct{}{}:
		defer func() { <-photoDecoders }()
	default:
		return fault{429, "A photo is being processed. Try again shortly."}
	}
	ctx := r.Context()
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var raw, display, status, mime string
	var expected int
	var timely bool
	if e = tx.QueryRow(ctx, "SELECT raw_key,display_key,status,mime,expected_bytes,expires_at>now() FROM tenant_photos WHERE id=$1 AND account_id=$2 FOR UPDATE", n, a).Scan(&raw, &display, &status, &mime, &expected, &timely); e != nil {
		return e
	}
	if status == "pending" || status == "approved" {
		return reply(w, 200, map[string]string{"status": status})
	}
	if status != "uploading" || !timely {
		return fault{409, "Request a new upload before sending this photo."}
	}
	obj, e := s.bucket.Client.GetObject(ctx, s.bucket.Name, raw, minio.GetObjectOptions{})
	if e != nil {
		return fault{503, "Photo storage is unavailable."}
	}
	defer obj.Close()
	data, e := io.ReadAll(io.LimitReader(obj, int64(expected+1)))
	if e != nil {
		return fault{422, "The uploaded image could not be read."}
	}
	if len(data) != expected {
		return fault{422, "The upload size differs from the submitted photo."}
	}
	clean, e := sanitizePhoto(data, mime)
	if e != nil {
		return e
	}
	if _, e = s.bucket.Client.PutObject(ctx, s.bucket.Name, display, bytes.NewReader(clean), int64(len(clean)), minio.PutObjectOptions{ContentType: "image/jpeg", DisableMultipart: true}); e != nil {
		return fault{503, "Unable to save the processed photo."}
	}
	if _, e = tx.Exec(ctx, "UPDATE tenant_photos SET status='pending' WHERE id=$1", n); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "DELETE FROM evidence_cleanup WHERE object_key=$1", display); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 200, map[string]string{"status": "pending"})
}

const publicPhoto = "p.status='approved' AND (p.review_id IS NULL OR EXISTS(SELECT FROM reviews r WHERE r.id=p.review_id AND r.status='published'))"

type photoItem struct {
	ID       int64  `json:"id"`
	Property int64  `json:"property_id"`
	Caption  string `json:"caption"`
	Status   string `json:"status"`
}

func photoItems(w http.ResponseWriter, rows pgx.Rows) error {
	defer rows.Close()
	items := []photoItem{}
	for rows.Next() {
		var x photoItem
		if e := rows.Scan(&x.ID, &x.Property, &x.Caption, &x.Status); e != nil {
			return e
		}
		items = append(items, x)
	}
	if e := rows.Err(); e != nil {
		return e
	}
	return reply(w, 200, map[string]any{"items": items})
}
func (s service) listPhotos(w http.ResponseWriter, r *http.Request) error {
	n, e := id(r)
	if e != nil {
		return e
	}
	before := int64(9223372036854775807)
	if v := r.URL.Query().Get("before"); v != "" {
		before, e = strconv.ParseInt(v, 10, 64)
		if e != nil || before <= 0 {
			return fault{400, "Invalid photo cursor."}
		}
	}
	var rows pgx.Rows
	if r.URL.Query().Get("mine") == "1" {
		a, e := s.photoAccount(r)
		if e != nil {
			return e
		}
		rows, e = s.api.DB.Query(r.Context(), "SELECT id,property_id,caption,status FROM tenant_photos WHERE property_id=$1 AND id<$2 AND account_id=$3 AND (status IN ('pending','approved') OR (status='uploading' AND expires_at>now())) ORDER BY id DESC LIMIT 30", n, before, a)
		if e != nil {
			return e
		}
	} else {
		rows, e = s.api.DB.Query(r.Context(), "SELECT id,property_id,caption,status FROM tenant_photos p WHERE property_id=$1 AND id<$2 AND "+publicPhoto+" ORDER BY id DESC LIMIT 30", n, before)
		if e != nil {
			return e
		}
	}
	return photoItems(w, rows)
}
func (s service) photoQueue(w http.ResponseWriter, r *http.Request) error {
	if !s.api.Moderator(r) {
		return fault{403, "Staff access required."}
	}
	rows, e := s.api.DB.Query(r.Context(), "SELECT id,property_id,caption,status FROM tenant_photos WHERE status='pending' ORDER BY id LIMIT 50")
	if e != nil {
		return e
	}
	return photoItems(w, rows)
}
func (s service) photoImage(w http.ResponseWriter, r *http.Request) error {
	n, e := id(r)
	if e != nil {
		return e
	}
	if s.bucket == nil {
		return fault{503, "Photo storage unavailable."}
	}
	condition := publicPhoto
	if s.api.Moderator(r) {
		condition = "p.status IN ('pending','approved')"
	}
	var key string
	if e = s.api.DB.QueryRow(r.Context(), "SELECT display_key FROM tenant_photos p WHERE id=$1 AND "+condition, n).Scan(&key); e != nil {
		return e
	}
	obj, e := s.bucket.Client.GetObject(r.Context(), s.bucket.Name, key, minio.GetObjectOptions{})
	if e != nil {
		return fault{503, "Photo unavailable."}
	}
	defer obj.Close()
	if _, e = obj.Stat(); e != nil {
		return fault{503, "Photo unavailable."}
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "sandbox")
	_, e = io.Copy(w, obj)
	return e
}
func (s service) removePhoto(w http.ResponseWriter, r *http.Request) error {
	a, e := s.photoAccount(r)
	if e != nil {
		return e
	}
	return s.photoDecision(w, r, a, "removed", "Removed by photographer.")
}
func (s service) decidePhoto(w http.ResponseWriter, r *http.Request) error {
	if !s.api.Moderator(r) {
		return fault{403, "Staff access required."}
	}
	var in struct{ Status, Reason string }
	if e := payload(r, &in); e != nil {
		return e
	}
	if (in.Status != "approved" && in.Status != "rejected" && in.Status != "removed") || !reason(in.Reason) {
		return fault{422, "Choose a decision and give a moderation reason."}
	}
	return s.photoDecision(w, r, 0, in.Status, in.Reason)
}
func (s service) photoDecision(w http.ResponseWriter, r *http.Request, account int64, target, note string) error {
	n, e := id(r)
	if e != nil {
		return e
	}
	ctx := r.Context()
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var status, key string
	if e = tx.QueryRow(ctx, "SELECT status,display_key FROM tenant_photos WHERE id=$1 AND ($2::bigint=0 OR account_id=$2) FOR UPDATE", n, account).Scan(&status, &key); e != nil {
		return e
	}
	if status == target {
		return reply(w, 200, map[string]string{"status": target})
	}
	if (target != "removed" && status != "pending") || status == "removed" {
		return fault{409, "This photo already has a decision."}
	}
	if _, e = tx.Exec(ctx, "UPDATE tenant_photos SET status=$2 WHERE id=$1", n, target); e != nil {
		return e
	}
	if target != "approved" {
		if _, e = tx.Exec(ctx, "INSERT INTO evidence_cleanup(object_key,due) VALUES($1,now()) ON CONFLICT(object_key) DO UPDATE SET due=now()", key); e != nil {
			return e
		}
	}
	if e = audit(ctx, tx, fmt.Sprintf("tenant photo %s", target), n, note); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 200, map[string]string{"status": target})
}
