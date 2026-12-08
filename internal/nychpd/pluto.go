package nychpd

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

const pluto = "64uk-42ks"

// Twenty publisher requests per run keep initial citywide geocoding bounded.
const parcelBudget = 6000

type point struct{ lat, lon float64 }

func (c Client) parcelPoints(ctx context.Context, batch []int64) (map[int64]point, error) {
	keys := make([]string, len(batch))
	allowed := make(map[int64]bool, len(batch))
	for i, k := range batch {
		keys[i] = strconv.FormatInt(k, 10)
		allowed[k] = true
	}
	q := url.Values{"$select": {"bbl,latitude,longitude"}, "$where": {"bbl in (" + strings.Join(keys, ",") + ")"}, "$limit": {"50000"}}
	var result map[int64]point
	err := c.read(ctx, "/resource/"+pluto+".csv", q, func(r io.Reader) error {
		rd := csv.NewReader(r)
		header, e := rd.Read()
		if e != nil || strings.Join(header, ",") != "bbl,latitude,longitude" {
			return fmt.Errorf("unexpected PLUTO coordinate CSV header")
		}
		result = make(map[int64]point, len(batch))
		ambiguous := map[int64]bool{}
		for rows := 0; ; rows++ {
			row, e := rd.Read()
			if errors.Is(e, io.EOF) {
				return nil
			}
			if e != nil {
				return e
			}
			if rows >= 49999 {
				return fmt.Errorf("PLUTO parcel batch exceeded the requested page")
			}
			raw, decimal, _ := strings.Cut(row[0], ".")
			key, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || strings.Trim(decimal, "0") != "" || !allowed[key] {
				return fmt.Errorf("unexpected parcel in PLUTO response")
			}
			lat, e1 := strconv.ParseFloat(row[1], 64)
			lon, e2 := strconv.ParseFloat(row[2], 64)
			if e1 != nil || e2 != nil || !(lat >= 40.45 && lat <= 40.95 && lon >= -74.30 && lon <= -73.68) {
				continue
			}
			v := point{lat, lon}
			if previous, ok := result[key]; ok && previous != v {
				ambiguous[key] = true
				delete(result, key)
			}
			if !ambiguous[key] {
				result[key] = v
			}
		}
	})
	return result, err
}

// Coordinates refreshes only pending parcels or a new official PLUTO version.
// HTTP happens outside the publishing transaction. Unknown and ambiguous lots remain unmapped.
func Coordinates(ctx context.Context, p *pgxpool.Pool, c Client) (int, error) {
	conn, err := p.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Release()
	var held bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,902))", pluto).Scan(&held); err != nil || !held {
		return 0, err
	}
	defer func() {
		cc, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, e := conn.Exec(cc, "SELECT pg_advisory_unlock(hashtextextended($1,902))", pluto); e != nil {
			conn.Conn().Close(cc)
		}
	}()
	version, err := c.version(ctx, pluto)
	if err != nil {
		return 0, err
	}
	rows, err := conn.Query(ctx, "SELECT DISTINCT bbl FROM nyc_hpd_parcels WHERE bbl IS NOT NULL AND pluto_updated<$1 ORDER BY bbl LIMIT $2", version, parcelBudget)
	if err != nil {
		return 0, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(keys) == 0 {
		return 0, err
	}
	all := make(map[int64]point, len(keys))
	var mu sync.Mutex
	g, groupCtx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for start := 0; start < len(keys); start += 300 {
		batch := keys[start:min(start+300, len(keys))]
		if groupCtx.Err() != nil {
			break
		}
		g.Go(func() error {
			found, e := c.parcelPoints(groupCtx, batch)
			if e != nil {
				return e
			}
			mu.Lock()
			for k, v := range found {
				all[k] = v
			}
			mu.Unlock()
			return nil
		})
	}
	if err = g.Wait(); err != nil {
		return 0, err
	}
	end, err := c.version(ctx, pluto)
	if err != nil {
		return 0, err
	}
	if end != version {
		return 0, fmt.Errorf("PLUTO changed during the geometry refresh")
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `CREATE TEMP TABLE pluto_points(bbl bigint PRIMARY KEY,lat double precision,lon double precision) ON COMMIT DROP`); err != nil {
		return 0, err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"pluto_points"}, []string{"bbl", "lat", "lon"}, pgx.CopyFromSlice(len(keys), func(i int) ([]any, error) {
		k := keys[i]
		if pt, ok := all[k]; ok {
			return []any{k, pt.lat, pt.lon}, nil
		}
		return []any{k, nil, nil}, nil
	}))
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `WITH marked AS (
 UPDATE nyc_hpd_parcels n SET pluto_updated=$1,checked_at=now(),status=CASE WHEN g.lat IS NULL THEN 'unmatched' ELSE 'matched' END
 FROM pluto_points g WHERE g.bbl=n.bbl AND n.pluto_updated<$1 RETURNING n.property_id,g.lat,g.lon)
 UPDATE properties p SET point=CASE WHEN m.lat IS NOT NULL THEN ST_SetSRID(ST_MakePoint(m.lon,m.lat),4326)::geography END FROM marked m WHERE p.id=m.property_id`, version)
	if err != nil {
		return 0, err
	}
	return len(all), tx.Commit(ctx)
}
