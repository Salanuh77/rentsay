package api

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type reviewInput struct {
	PropertyID     *int64         `json:"property_id"`
	StartMonth     string         `json:"start_month"`
	EndMonth       string         `json:"end_month"`
	Rating         int            `json:"rating"`
	Body           string         `json:"body"`
	Again          *bool          `json:"would_rent_again"`
	Scores         map[string]int `json:"scores"`
	PropertyScores map[string]int `json:"property_scores"`
}

func textLength(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max
}
func (v *reviewInput) validate(now time.Time) (time.Time, time.Time, error) {
	v.Body = strings.TrimSpace(v.Body)
	start, e1 := time.Parse("2006-01", v.StartMonth)
	end, e2 := time.Parse("2006-01", v.EndMonth)
	if e1 != nil || e2 != nil || start.Year() < 1900 || end.Before(start) || end.After(now) {
		return start, end, bad("Use a completed or current tenancy period in YYYY-MM format.")
	}
	if v.Again == nil || v.Rating < 1 || v.Rating > 5 || !textLength(v.Body, 30, 3000) {
		return start, end, bad("Choose 1–5 stars, answer whether you would rent again and write 30–3000 characters.")
	}
	if v.PropertyID != nil && *v.PropertyID <= 0 {
		return start, end, bad("Invalid property ID.")
	}
	if len(v.Scores) > 10 {
		return start, end, bad("Too many rating categories.")
	}
	if len(v.PropertyScores) > 0 && v.PropertyID == nil {
		return start, end, bad("Select a linked property to rate its features.")
	}
	if len(v.PropertyScores) > 12 {
		return start, end, bad("Too many property categories.")
	}
	for _, score := range v.PropertyScores {
		if score < 1 || score > 5 {
			return start, end, bad("Property ratings must be 1–5.")
		}
	}
	for _, score := range v.Scores {
		if score < 1 || score > 5 {
			return start, end, bad("Category ratings must be 1–5.")
		}
	}
	return start, end, nil
}
func (s *Server) review(w http.ResponseWriter, r *http.Request) error {
	account, e := s.AccountID(r)
	if e != nil {
		return e
	}
	id, e := idParam(r)
	if e != nil {
		return e
	}
	var v reviewInput
	if e = read(r, &v); e != nil {
		return e
	}
	start, end, e := v.validate(time.Now().UTC())
	if e != nil {
		return e
	}
	ctx := r.Context()
	if e = s.allow(ctx, "review", strconv.FormatInt(account, 10), 8, 24*time.Hour); e != nil {
		return e
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	// Serialize same-account submissions so concurrent overlapping periods cannot both pass.
	var lock int64
	if e = tx.QueryRow(ctx, "SELECT id FROM accounts WHERE id=$1 FOR UPDATE", account).Scan(&lock); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRow(ctx, eligibilitySQL, id).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		return invalid("This profile has no documented rental responsibility.")
	}
	if v.PropertyID != nil {
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM relationships x WHERE landlord_id=$1 AND property_id=$2 AND `+tenantReviewRole+`
 AND (effective_from IS NULL OR effective_from<($4::date+interval '1 month')) AND (effective_to IS NULL OR effective_to>=$3::date)
 AND (withdrawn_at IS NULL OR withdrawn_at::date>=$3::date))`, id, *v.PropertyID, start, end).Scan(&exists)
		if e != nil {
			return e
		}
		if !exists {
			return invalid("This property has no documented relationship with the landlord during those months.")
		}
	}
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM reviews WHERE account_id=$1 AND landlord_id=$2 AND start_month<=$4 AND end_month>=$3)", account, id, start, end).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return failure{409, "You already reviewed this landlord for an overlapping tenancy."}
	}
	var reviewID int64
	e = tx.QueryRow(ctx, `INSERT INTO reviews(landlord_id,account_id,property_id,start_month,end_month,rating,would_rent_again,body) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, id, account, v.PropertyID, start, end, v.Rating, *v.Again, v.Body).Scan(&reviewID)
	if e != nil {
		return e
	}
	for category, score := range v.Scores {
		cmd, e := tx.Exec(ctx, "INSERT INTO review_scores(review_id,category,score) SELECT $1,slug,$3 FROM review_categories WHERE slug=$2", reviewID, category, score)
		if e != nil {
			return e
		}
		if cmd.RowsAffected() != 1 {
			return bad("Unknown review category.")
		}
	}
	for category, score := range v.PropertyScores {
		tag, e := tx.Exec(ctx, "INSERT INTO property_review_scores(review_id,property_id,category,score) SELECT $1,$2,slug,$4 FROM property_categories WHERE slug=$3", reviewID, *v.PropertyID, category, score)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return bad("Unknown property rating category.")
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return send(w, 201, obj{"id": reviewID, "status": "pending"})
}
func (s *Server) request(w http.ResponseWriter, r *http.Request) error {
	account, e := s.AccountID(r)
	if e != nil {
		return e
	}
	var v struct {
		Kind, Details string
		LandlordID    *int64 `json:"landlord_id"`
		ReviewID      *int64 `json:"review_id"`
	}
	if e = read(r, &v); e != nil {
		return e
	}
	v.Details = strings.TrimSpace(v.Details)
	if !textLength(v.Details, 10, 2000) {
		return bad("Provide 10–2000 characters of detail.")
	}
	switch v.Kind {
	case "profile":
		if v.LandlordID != nil || v.ReviewID != nil {
			return bad("Profile requests describe a missing profile.")
		}
	case "report", "dispute":
		if v.ReviewID == nil {
			return bad("Specify the review ID.")
		}
	case "correction":
		if v.LandlordID == nil {
			return bad("Specify the landlord ID.")
		}
	default:
		return bad("Invalid request kind.")
	}
	ctx := r.Context()
	if e = s.allow(ctx, "request", strconv.FormatInt(account, 10), 15, 24*time.Hour); e != nil {
		return e
	}
	if v.ReviewID != nil {
		var owner int64
		e = s.DB.QueryRow(ctx, "SELECT landlord_id FROM reviews WHERE id=$1 AND status='published'", *v.ReviewID).Scan(&owner)
		if e != nil {
			return e
		}
		if v.LandlordID != nil && *v.LandlordID != owner {
			return invalid("Review belongs to another landlord.")
		}
		v.LandlordID = &owner
	}
	var id int64
	e = s.DB.QueryRow(ctx, "INSERT INTO moderation_reports(account_id,kind,landlord_id,review_id,details) VALUES($1,$2,$3,$4,$5) RETURNING id", account, v.Kind, v.LandlordID, v.ReviewID, v.Details).Scan(&id)
	if e != nil {
		return e
	}
	return send(w, 201, obj{"id": id, "status": "open"})
}
func (s *Server) response(w http.ResponseWriter, r *http.Request) error {
	account, e := s.AccountID(r)
	if e != nil {
		return e
	}
	id, e := idParam(r)
	if e != nil {
		return e
	}
	var v struct{ Body string }
	if e = read(r, &v); e != nil {
		return e
	}
	v.Body = strings.TrimSpace(v.Body)
	if !textLength(v.Body, 10, 2000) {
		return bad("Write 10–2000 characters.")
	}
	ctx := r.Context()
	if e = s.allow(ctx, "response", strconv.FormatInt(account, 10), 30, 24*time.Hour); e != nil {
		return e
	}
	var responseID int64
	e = s.DB.QueryRow(ctx, `INSERT INTO landlord_responses(review_id,account_id,body)
 SELECT r.id,$2,$3 FROM reviews r JOIN verified_representatives v ON v.landlord_id=r.landlord_id WHERE r.id=$1 AND r.status='published' AND v.account_id=$2 RETURNING review_id`, id, account, v.Body).Scan(&responseID)
	if errors.Is(e, pgx.ErrNoRows) {
		return failure{403, "Only a verified representative can respond to this published review."}
	}
	if e != nil {
		return e
	}
	return send(w, 201, obj{"id": responseID, "status": "pending"})
}
