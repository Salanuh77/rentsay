package ops

import (
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
)

const network = `WITH RECURSIVE network(id) AS (
 SELECT id FROM landlords WHERE id=$1 UNION
 SELECT CASE WHEN e.left_id=n.id THEN e.right_id ELSE e.left_id END FROM entity_candidates e
 JOIN network n ON n.id IN(e.left_id,e.right_id) WHERE e.status='confirmed'
) `

func (s service) linked(w http.ResponseWriter, r *http.Request) error {
	n, e := id(r)
	if e != nil {
		return e
	}
	rows, e := s.api.DB.Query(r.Context(), network+"SELECT l.id,l.name,l.kind FROM network n JOIN directory_landlords l ON l.id=n.id WHERE l.id<>$1 AND EXISTS(SELECT FROM directory_landlords WHERE id=$1) ORDER BY l.name,l.id", n)
	if e != nil {
		return e
	}
	items, e := pgx.CollectRows(rows, pgx.RowToMap)
	if e != nil {
		return e
	}
	return reply(w, 200, map[string]any{"items": items})
}
func (s service) candidates(w http.ResponseWriter, r *http.Request) error {
	n, e := id(r)
	if e != nil {
		return e
	}
	rows, e := s.api.DB.Query(r.Context(), `SELECT b.id,b.name,b.kind,similarity(lower(b.name),lower(a.name))::float8 AS name_similarity FROM landlords a JOIN landlords b ON a.id<>b.id AND lower(b.name)%lower(a.name) WHERE a.id=$1 ORDER BY name_similarity DESC,b.id LIMIT 25`, n)
	if e != nil {
		return e
	}
	items, e := pgx.CollectRows(rows, pgx.RowToMap)
	if e != nil {
		return e
	}
	return reply(w, 200, map[string]any{"items": items})
}
func (s service) decideIdentity(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		LeftID         int64 `json:"left_id"`
		RightID        int64 `json:"right_id"`
		Action, Reason string
		EvidenceURL    string `json:"evidence_url"`
	}
	if e := payload(r, &in); e != nil {
		return e
	}
	left, right := min(in.LeftID, in.RightID), max(in.LeftID, in.RightID)
	if left <= 0 || left == right || !reason(in.Reason) || !sourceURL(in.EvidenceURL) || (in.Action != "merge" && in.Action != "split") {
		return fault{422, "Specify two distinct profiles, a merge or split, supporting source and reason."}
	}
	ctx := r.Context()
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(76268042)"); e != nil {
		return e
	}
	var count int
	e = tx.QueryRow(ctx, "SELECT count(*) FROM landlords WHERE id IN ($1,$2)", left, right).Scan(&count)
	if e != nil {
		return e
	}
	if count != 2 {
		return fault{404, "Profile not found."}
	}
	if in.Action == "merge" {
		var connected bool
		if e = tx.QueryRow(ctx, network+"SELECT EXISTS(SELECT FROM network WHERE id=$2)", left, right).Scan(&connected); e != nil {
			return e
		}
		if connected {
			return fault{409, "Profiles are already connected."}
		}
		_, e = tx.Exec(ctx, `INSERT INTO entity_candidates(left_id,right_id,confidence,reason,status) VALUES($1,$2,1,$3,'confirmed') ON CONFLICT(left_id,right_id) DO UPDATE SET confidence=1,reason=excluded.reason,status='confirmed'`, left, right, in.Reason+" "+in.EvidenceURL)
	} else {
		tag, err := tx.Exec(ctx, "UPDATE entity_candidates SET status='split',reason=$3 WHERE left_id=$1 AND right_id=$2 AND status='confirmed'", left, right, in.Reason+" "+in.EvidenceURL)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fault{409, "Select a confirmed direct identity link."}
		}
	}
	if e != nil {
		return e
	}
	if e = audit(ctx, tx, in.Action, left, fmt.Sprintf("profile %d; %s %s", right, in.Reason, in.EvidenceURL)); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 200, map[string]string{"status": in.Action})
}
