package mailnotify

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net/textproto"
	"time"
)

const maxAttempts = 6

type Worker struct {
	DB     *pgxpool.Pool
	Config Config
	Send   func(context.Context, string) error
}

func (w Worker) Configure(ctx context.Context) error {
	tx, e := w.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	key := w.Config.routeKey()
	var generation int64
	e = tx.QueryRow(ctx, `UPDATE staff_mail_route SET generation=generation+CASE WHEN delivery_key<>$1 THEN 1 ELSE 0 END,delivery_key=$1 WHERE singleton RETURNING generation`, key).Scan(&generation)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE staff_mail_outbox SET state='cancelled',lease=NULL,finished_at=now() WHERE generation<>$1 AND state IN ('pending','sending')`, generation); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// Deliver claims one eligible event. A committed lease bounds concurrent work and survives a process crash.
func (w Worker) Deliver(ctx context.Context) (bool, error) {
	if !w.Config.Enabled {
		return false, nil
	}
	var id, lease string
	var tries int
	if _, e := w.DB.Exec(ctx, `UPDATE staff_mail_outbox SET state='dead',finished_at=now(),lease=NULL,last_error='delivery attempts exhausted' WHERE state='sending' AND due<=now() AND attempts>=$1`, maxAttempts); e != nil {
		return false, e
	}
	e := w.DB.QueryRow(ctx, `WITH candidate AS (
 SELECT m.id FROM staff_mail_outbox m JOIN staff_mail_route r ON r.singleton AND r.generation=m.generation
 WHERE r.delivery_key=$1 AND m.due<=now() AND m.state IN('pending','sending') AND m.attempts<$2
 ORDER BY m.due,m.created_at FOR UPDATE OF m SKIP LOCKED LIMIT 1)
 UPDATE staff_mail_outbox m SET state='sending',attempts=attempts+1,due=now()+interval '60 seconds',lease=gen_random_uuid()
 FROM candidate c WHERE m.id=c.id RETURNING m.id::text,m.lease::text,m.attempts`, w.Config.routeKey(), maxAttempts).Scan(&id, &lease, &tries)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	send := w.Send
	if send == nil {
		send = Sender{Config: w.Config}.Send
	}
	deliveryErr := send(ctx, id)
	state := "sent"
	var detail any
	if deliveryErr != nil {
		state = "pending"
		detail = "SMTP delivery failed"
		var reply *textproto.Error
		if tries >= maxAttempts || errors.As(deliveryErr, &reply) && reply.Code >= 500 && reply.Code <= 599 {
			state = "dead"
		}
	}
	backoff := 30 * (1 << (tries - 1))
	_, e = w.DB.Exec(ctx, `UPDATE staff_mail_outbox SET state=$3,last_error=$4,lease=NULL,
 due=CASE WHEN $3='pending' THEN now()+make_interval(secs=>$5) ELSE due END,
 finished_at=CASE WHEN $3 IN('sent','dead') THEN now() END WHERE id=$1::uuid AND lease=$2::uuid AND state='sending'`, id, lease, state, detail, backoff)
	if e == nil && deliveryErr != nil {
		slog.Warn("staff notification delivery deferred or stopped", "job", id, "attempt", tries, "state", state)
	}
	return true, e
}
func (w Worker) Run(ctx context.Context) {
	for {
		if e := w.Configure(ctx); e == nil {
			break
		} else if ctx.Err() == nil {
			slog.Error("staff email route setup failed", "error", e)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}
	if !w.Config.Enabled {
		return
	}
	var nextPrune time.Time
	for ctx.Err() == nil {
		if time.Now().After(nextPrune) {
			if _, e := w.DB.Exec(ctx, "DELETE FROM staff_mail_outbox WHERE state IN ('sent','cancelled') AND finished_at < now()-interval '30 days'"); e != nil && ctx.Err() == nil {
				slog.Error("staff email outbox cleanup failed", "error", e)
			}
			nextPrune = time.Now().Add(time.Hour)
		}
		worked, e := w.Deliver(ctx)
		if e != nil && ctx.Err() == nil {
			slog.Error("staff email outbox unavailable", "error", e)
		}
		wait := 5 * time.Second
		if worked && e == nil {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
