package mailnotify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func AccountOrigin(raw string) (string, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("configure a public account origin without a path")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
		return "", fmt.Errorf("account origin requires HTTPS or loopback HTTP")
	}
	return strings.TrimSuffix(raw, "/"), nil
}

type VerificationDelivery interface {
	SendVerification(context.Context, string, string, string) error
}
type VerificationWorker struct {
	DB     *pgxpool.Pool
	Origin string
	Sender VerificationDelivery
}

func (w VerificationWorker) DeliverOne(ctx context.Context) (bool, error) {
	tx, err := w.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var account int64
	var recipient string
	err = tx.QueryRow(ctx, `SELECT account_id,email FROM auth_email_challenges WHERE sent_at IS NULL AND expires_at>now() AND due<=now() AND attempts<6 ORDER BY due FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&account, &recipient)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var token [32]byte
	if _, err = rand.Read(token[:]); err != nil {
		return false, err
	}
	digest := sha256.Sum256(token[:])
	link := w.Origin + "/account/verify#token=" + base64.RawURLEncoding.EncodeToString(token[:])
	if err = w.Sender.SendVerification(ctx, hex.EncodeToString(digest[:12]), recipient, link); err != nil {
		_, err = tx.Exec(ctx, `UPDATE auth_email_challenges SET attempts=attempts+1,due=now()+make_interval(secs=>(60*power(2,attempts))::int) WHERE account_id=$1`, account)
		if err != nil {
			return false, err
		}
		if err = tx.Commit(ctx); err != nil {
			return false, err
		}
		return true, errors.New("verification mail delivery deferred")
	}
	if _, err = tx.Exec(ctx, "UPDATE auth_email_challenges SET sent_at=now(),digest=$2 WHERE account_id=$1", account, digest[:]); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
func (w VerificationWorker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if _, err := w.DB.Exec(ctx, "DELETE FROM auth_email_challenges WHERE expires_at<=now()"); err != nil && ctx.Err() == nil {
			log.Print("Verification mail cleanup deferred")
		}
		for i := 0; i < 32; i++ {
			sent, err := w.DeliverOne(ctx)
			if err != nil {
				if ctx.Err() == nil {
					log.Print("Verification mail delivery deferred")
				}
				break
			}
			if !sent {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
