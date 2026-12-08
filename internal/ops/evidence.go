package ops

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"

	"io"
	"mime"
	"net/http"

	"strings"
)

const maxEvidence = 5 << 20

func (s service) upload(w http.ResponseWriter, r *http.Request) error {
	account, e := s.api.AccountID(r)
	if e != nil {
		return fault{401, "Sign in to attach verification."}
	}
	review, e := id(r)
	if e != nil {
		return e
	}
	if s.bucket == nil {
		return fault{503, "Private verification storage is unavailable."}
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/pdf" {
		return fault{415, "Upload a redacted PDF."}
	}
	ctx := r.Context()
	var exists bool
	e = s.api.DB.QueryRow(ctx, "SELECT EXISTS(SELECT FROM verification_records WHERE review_id=$1) FROM reviews WHERE id=$1 AND account_id=$2", review, account).Scan(&exists)
	if e != nil {
		return e
	}
	if exists {
		return fault{409, "Verification has already been submitted."}
	}
	data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEvidence))
	if e != nil {
		return fault{413, "Upload a PDF of 5 MiB or less."}
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return fault{422, "The uploaded file must be a PDF."}
	}
	var nonce [24]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return e
	}
	key := "tenancy/" + hex.EncodeToString(nonce[:]) + ".pdf"
	// Register a delayed cleanup before uploading. A failed or interrupted upload can now be reclaimed.
	if _, e = s.api.DB.Exec(ctx, "INSERT INTO evidence_cleanup(object_key,due) VALUES($1,now()+interval '1 hour')", key); e != nil {
		return e
	}
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM verification_records WHERE review_id=$1) FROM reviews WHERE id=$1 AND account_id=$2 FOR UPDATE", review, account).Scan(&exists)
	if e != nil {
		return e
	}
	if exists {
		return fault{409, "Verification has already been submitted."}
	}
	_, e = s.bucket.Client.PutObject(ctx, s.bucket.Name, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: "application/pdf", DisableMultipart: true})
	if e != nil {
		return fault{503, "Private storage could not accept the document."}
	}
	_, e = tx.Exec(ctx, `INSERT INTO verification_records(review_id,method,private_object_key) VALUES($1,'redacted document',$2)`, review, key)
	if e != nil {

		return e
	}
	if _, e = tx.Exec(ctx, "DELETE FROM evidence_cleanup WHERE object_key=$1", key); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 201, map[string]string{"status": "pending"})
}
func (s service) document(w http.ResponseWriter, r *http.Request) error {
	n, e := id(r)
	if e != nil {
		return e
	}
	if s.bucket == nil {
		return fault{503, "Private storage unavailable."}
	}
	var key string
	if e = s.api.DB.QueryRow(r.Context(), "SELECT private_object_key FROM verification_records WHERE review_id=$1 AND private_object_key IS NOT NULL AND NOT verified", n).Scan(&key); e != nil {
		return e
	}
	obj, e := s.bucket.Client.GetObject(r.Context(), s.bucket.Name, key, minio.GetObjectOptions{})
	if e != nil {
		return e
	}
	defer obj.Close()
	if _, e = obj.Stat(); e != nil {
		return fault{503, "The document could not be retrieved."}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=review-%d.pdf", n))
	w.Header().Set("Content-Security-Policy", "sandbox")
	_, e = io.Copy(w, obj)
	return e
}
func (s service) verify(w http.ResponseWriter, r *http.Request) error {
	n, e := id(r)
	if e != nil {
		return e
	}
	var in struct {
		Verified *bool
		Reason   string
	}
	if e = payload(r, &in); e != nil {
		return e
	}
	if in.Verified == nil || !reason(in.Reason) {
		return fault{422, "Provide a decision and reason."}
	}
	ctx := r.Context()
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var key *string
	e = tx.QueryRow(ctx, "SELECT private_object_key FROM verification_records WHERE review_id=$1 FOR UPDATE", n).Scan(&key)
	if e != nil {
		return e
	}
	if key == nil {
		return fault{409, "The document already has a decision."}
	}
	if s.bucket == nil {
		return fault{503, "Private storage unavailable."}
	}
	if _, e = tx.Exec(ctx, "INSERT INTO evidence_cleanup(object_key,due) VALUES($1,now()) ON CONFLICT(object_key) DO UPDATE SET due=now()", *key); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "UPDATE verification_records SET verified=$2,private_object_key=NULL WHERE review_id=$1", n, *in.Verified); e != nil {
		return e
	}
	if e = audit(ctx, tx, "verification", n, in.Reason); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 200, map[string]bool{"verified": *in.Verified})
}
func audit(ctx context.Context, tx pgx.Tx, op string, target int64, note string) error {
	_, e := tx.Exec(ctx, "INSERT INTO moderation_audit(operation,target,reason) VALUES($1,$2,$3)", op, target, strings.TrimSpace(note))
	return e
}
