package api

import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
)

func (s *Server) queue(w http.ResponseWriter, r *http.Request) error {
	// All three lists are keyset paged independently using the same after-ID bound.
	var after int64
	if raw := r.URL.Query().Get("after"); raw != "" {
		var e error
		after, e = idValue(raw)
		if e != nil {
			return e
		}
	}
	queries := map[string]string{
		"reviews":   `SELECT jsonb_build_object('id',r.id,'landlord_id',r.landlord_id,'handle',a.handle,'body',r.body,'rating',r.rating) FROM reviews r JOIN accounts a ON a.id=r.account_id WHERE r.status='pending' AND r.id>$1 ORDER BY r.id LIMIT 50`,
		"responses": `SELECT jsonb_build_object('id',x.review_id,'body',x.body,'landlord_id',r.landlord_id) FROM landlord_responses x JOIN reviews r ON x.review_id=r.id WHERE x.status='pending' AND x.review_id>$1 ORDER BY x.review_id LIMIT 50`,
		"requests":  `SELECT jsonb_build_object('id',id,'kind',kind,'details',details,'landlord_id',landlord_id,'review_id',review_id) FROM moderation_reports WHERE status='open' AND id>$1 ORDER BY id LIMIT 50`}
	out := obj{}
	for key, sql := range queries {
		rows, e := s.DB.Query(r.Context(), sql, after)
		if e != nil {
			return e
		}
		out[key], e = jsonRows(rows)
		if e != nil {
			return e
		}
	}
	return send(w, 200, out)
}
func (s *Server) decide(kind string) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, e := idParam(r)
		if e != nil {
			return e
		}
		var v struct{ Status, Reason string }
		if e = read(r, &v); e != nil {
			return e
		}
		v.Reason = strings.TrimSpace(v.Reason)
		if !textLength(v.Reason, 3, 1000) {
			return bad("Provide a moderation reason (3–1000 characters).")
		}
		table, key := "reviews", "id"
		if kind == "requests" {
			table = "moderation_reports"
			if v.Status != "resolved" && v.Status != "declined" {
				return bad("Choose resolved or declined.")
			}
		} else {
			if v.Status != "published" && v.Status != "rejected" {
				return bad("Choose published or rejected.")
			}
			if kind == "responses" {
				table, key = "landlord_responses", "review_id"
			}
		}
		ctx := r.Context()
		tx, e := s.DB.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		var prior string
		if e = tx.QueryRow(ctx, "SELECT status FROM "+table+" WHERE "+key+"=$1 FOR UPDATE", id).Scan(&prior); e != nil {
			return e
		}
		if prior != v.Status {
			cmd, e := tx.Exec(ctx, "UPDATE "+table+" SET status=$2 WHERE "+key+"=$1", id, v.Status)
			if e != nil {
				return e
			}
			if cmd.RowsAffected() != 1 {
				return pgx.ErrNoRows
			}
			_, e = tx.Exec(ctx, "INSERT INTO moderation_audit(operation,target,reason) VALUES($1,$2,$3)", kind+"."+v.Status, id, v.Reason)
			if e != nil {
				return e
			}
		}
		if e = tx.Commit(ctx); e != nil {
			return e
		}
		return send(w, 200, obj{"id": id, "status": v.Status})
	}
}
