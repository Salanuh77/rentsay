package propertyphotos

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HTTPClient shares a Wikimedia request budget across every worker and CLI replica.
// Reserving a slot commits immediately; idle wait time consumes no database connection.
func HTTPClient(db *pgxpool.Pool) *http.Client {
	return &http.Client{Timeout: 45 * time.Second, Transport: commonsPacing{db: db, base: http.DefaultTransport}}
}

type commonsPacing struct {
	db   *pgxpool.Pool
	base http.RoundTripper
}

func (t commonsPacing) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "commons.wikimedia.org" {
		return t.base.RoundTrip(r)
	}
	var wait float64
	err := t.db.QueryRow(r.Context(), `UPDATE photo_publisher_pacing SET next_slot=greatest(next_slot,clock_timestamp())+interval '1 second'
 WHERE host='commons.wikimedia.org' AND next_slot<clock_timestamp()+interval '30 seconds'
 RETURNING greatest(0,extract(epoch FROM next_slot-interval '1 second'-clock_timestamp()))::float8`).Scan(&wait)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("Commons request budget busy or publisher requested a pause")
	}
	if err != nil {
		return nil, err
	}
	timer := time.NewTimer(time.Duration(wait * float64(time.Second)))
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		return nil, r.Context().Err()
	case <-timer.C:
	}
	resp, err := t.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		delay := retryDelay(resp.Header.Get("Retry-After"), time.Now())
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		_, err = t.db.Exec(ctx, `UPDATE photo_publisher_pacing SET next_slot=greatest(next_slot,clock_timestamp()+($1::bigint*interval '1 second')) WHERE host='commons.wikimedia.org'`, int64(delay.Seconds()))
		cancel()
		if err != nil {
			resp.Body.Close()
			return nil, err
		}
	}
	return resp, nil
}
func retryDelay(raw string, now time.Time) time.Duration {
	if sec, e := strconv.Atoi(raw); e == nil && sec > 0 {
		return time.Duration(min(sec, 604800)) * time.Second
	}
	if at, e := http.ParseTime(raw); e == nil && at.After(now) {
		return min(at.Sub(now), 7*24*time.Hour)
	}
	return time.Minute
}
