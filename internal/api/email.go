package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type accountInfo struct {
	Handle               string  `json:"handle"`
	Email                *string `json:"email"`
	EmailVerified        bool    `json:"email_verified"`
	VerificationRequired bool    `json:"verification_required"`
	GoogleLinked         bool    `json:"google_linked"`
}

func (s *Server) sendAccount(w http.ResponseWriter, r *http.Request, id int64) error {
	var a accountInfo
	err := s.DB.QueryRow(r.Context(), "SELECT handle,email,email_verified_at IS NOT NULL,verification_required,google_subject IS NOT NULL FROM accounts WHERE id=$1", id).Scan(&a.Handle, &a.Email, &a.EmailVerified, &a.VerificationRequired, &a.GoogleLinked)
	if err != nil {
		return err
	}
	return send(w, 200, a)
}
func (s *Server) authOptions(w http.ResponseWriter, _ *http.Request) error {
	return send(w, 200, obj{"google": s.cfg.Google != nil, "email_verification": s.cfg.EmailVerification})
}

func privateEmail(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	a, err := mail.ParseAddress(v)
	if err != nil || len(v) > 254 || a.Address != v || a.Name != "" || strings.ContainsAny(v, "\r\n<>") || strings.IndexFunc(v, func(r rune) bool { return r > 127 }) >= 0 {
		return "", bad("Enter a valid email address.")
	}
	return strings.ToLower(v), nil
}
func (s *Server) limitMail(ctx context.Context, v string) error {
	return s.allow(ctx, "verify-email-recipient", v, 5, time.Hour)
}
func queueEmail(ctx context.Context, tx pgx.Tx, id int64, email string) error {
	_, err := tx.Exec(ctx, `INSERT INTO auth_email_challenges(account_id,email)VALUES($1,$2)
 ON CONFLICT(account_id) DO UPDATE SET email=excluded.email,digest=NULL,created_at=now(),expires_at=now()+interval '24 hours',sent_at=NULL,due=now(),attempts=0`, id, email)
	return err
}
func (s *Server) requestVerification(w http.ResponseWriter, r *http.Request) error {
	if !s.cfg.EmailVerification {
		return failure{503, "Email verification is unavailable."}
	}
	id, err := s.sessionID(r)
	if err != nil {
		return err
	}
	var in struct {
		Email string `json:"email"`
	}
	if err = read(r, &in); err != nil {
		return err
	}
	email, err := privateEmail(in.Email)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err = s.allow(ctx, "verify-email-account", strconv.FormatInt(id, 10), 5, time.Hour); err != nil {
		return err
	}
	if err = s.limitMail(ctx, email); err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	command, err := tx.Exec(ctx, "UPDATE accounts SET email=$2 WHERE id=$1 AND email_verified_at IS NULL", id, email)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return failure{409, "This account already has a verified email address."}
	}
	if err = queueEmail(ctx, tx, id, email); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return send(w, 202, obj{"status": "queued"})
}
func (s *Server) verifyEmail(w http.ResponseWriter, r *http.Request) error {
	id, err := s.sessionID(r)
	if err != nil {
		return err
	}
	var in struct {
		Token string `json:"token"`
	}
	if err = read(r, &in); err != nil {
		return err
	}
	raw, err := base64.RawURLEncoding.DecodeString(in.Token)
	if err != nil || len(raw) != 32 {
		return bad("This verification link is invalid or expired.")
	}
	digest := sha256.Sum256(raw)
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var email string
	if err = tx.QueryRow(ctx, "SELECT coalesce(email,'') FROM accounts WHERE id=$1 FOR UPDATE", id).Scan(&email); err != nil {
		return err
	}
	var matched int64
	err = tx.QueryRow(ctx, `DELETE FROM auth_email_challenges WHERE account_id=$1 AND email=$2 AND digest=$3 AND sent_at IS NOT NULL AND expires_at>now() RETURNING account_id`, id, email, digest[:]).Scan(&matched)
	if errors.Is(err, pgx.ErrNoRows) {
		return bad("This verification link is invalid or expired.")
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE accounts SET email_verified_at=now(),verification_required=false WHERE id=$1", id); err != nil {
		return err
	}
	// Sessions issued before mailbox ownership was confirmed cannot inherit the new access.
	if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE account_id=$1", id); err != nil {
		return err
	}
	session, err := issueSession(ctx, tx, id)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(session, sessionDays*86400))
	return send(w, 200, obj{"status": "verified"})
}
