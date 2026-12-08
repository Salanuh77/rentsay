package graph

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vikstrous/dataloadgen"
)

type pageKey struct {
	Parent  int64  `json:"parent"`
	Cursor  int64  `json:"cursor"`
	Size    int    `json:"size"`
	Dataset string `json:"dataset"`
	Geoid   string `json:"geoid"`
}
type pageResult[T any] struct {
	Items []*T
	Next  *string
}
type loader[T any] = dataloadgen.Loader[pageKey, *pageResult[T]]
type loaders struct {
	unavailable     atomic.Bool
	landlord        *loader[Landlord]
	property        *loader[Property]
	region          *loader[Region]
	rentals, owners *loader[Relationship]
	feedback        *loader[TenantReview]
	photos          *loader[PropertyImage]
	listings        *loader[Listing]
	regionSites     *loader[Property]
}
type contextKey struct{}

func from(ctx context.Context) *loaders { return ctx.Value(contextKey{}).(*loaders) }

func batch[T any](db *pgxpool.Pool, selection string) *loader[T] {
	query := `WITH keys AS (SELECT ordinality AS slot, r.* FROM jsonb_array_elements($1::jsonb) WITH ORDINALITY AS raw(value,ordinality)
 CROSS JOIN LATERAL jsonb_to_record(raw.value) AS r(parent bigint, cursor bigint, size int,dataset text,geoid text))
 SELECT k.slot, row.id, row.payload FROM keys k CROSS JOIN LATERAL (` + selection + ` LIMIT k.size+1) row(id,payload) ORDER BY k.slot,row.id`
	return dataloadgen.NewLoader(func(ctx context.Context, keys []pageKey) ([]*pageResult[T], []error) {
		items := make([]*pageResult[T], len(keys))
		last := make([]int64, len(keys))
		for i := range items {
			items[i] = &pageResult[T]{Items: make([]*T, 0)}
		}
		fail := func() ([]*pageResult[T], []error) {
			from(ctx).unavailable.Store(true)
			errs := make([]error, len(keys))
			for i := range errs {
				errs[i] = errors.New("Rental data is temporarily unavailable.")
			}
			return items, errs
		}
		data, err := json.Marshal(keys)
		if err != nil {
			return fail()
		}
		rows, err := db.Query(ctx, query, data)
		if err != nil {
			return fail()
		}
		defer rows.Close()
		for rows.Next() {
			var slot int
			var id int64
			var body []byte
			if err = rows.Scan(&slot, &id, &body); err != nil {
				return fail()
			}
			i := slot - 1
			if len(items[i].Items) == keys[i].Size {
				next := strconv.FormatInt(last[i], 10)
				items[i].Next = &next
				continue
			}
			record := new(T)
			if json.Unmarshal(body, record) != nil {
				return fail()
			}
			items[i].Items = append(items[i].Items, record)
			last[i] = id
		}
		if rows.Err() != nil {
			return fail()
		}
		return items, nil
	}, dataloadgen.WithWait(time.Millisecond), dataloadgen.WithBatchCapacity(64))
}

func newLoaders(db *pgxpool.Pool) *loaders {
	return &loaders{landlord: batch[Landlord](db, landlordSQL), property: batch[Property](db, propertySQL), region: batch[Region](db, regionSQL),
		rentals: batch[Relationship](db, landlordRelationships), owners: batch[Relationship](db, propertyRelationships),
		feedback: batch[TenantReview](db, reviews), photos: batch[PropertyImage](db, images), listings: batch[Listing](db, listings), regionSites: batch[Property](db, regionProperties)}
}

func key(id string, after *string, first int) (pageKey, error) {
	parent, e := strconv.ParseInt(id, 10, 64)
	if e != nil || parent < 1 {
		return pageKey{}, errors.New("Invalid record ID.")
	}
	k := pageKey{Parent: parent, Size: first}
	return bounds(k, after)
}
func bounds(k pageKey, after *string) (pageKey, error) {
	if k.Size < 1 || k.Size > 50 {
		return k, errors.New("first must be between 1 and 50.")
	}
	if after != nil {
		var e error
		k.Cursor, e = strconv.ParseInt(*after, 10, 64)
		if e != nil || k.Cursor < 1 {
			return k, errors.New("Invalid pagination cursor.")
		}
	}
	return k, nil
}
func regionKey(dataset, geoid string) (pageKey, error) {
	if strings.TrimSpace(dataset) == "" || len(dataset) > 160 || strings.TrimSpace(geoid) == "" || len(geoid) > 40 {
		return pageKey{}, errors.New("Invalid geography identifier.")
	}
	return pageKey{Dataset: dataset, Geoid: geoid, Size: 1}, nil
}
func singular[T any](ctx context.Context, l *loader[T], k pageKey) (*T, error) {
	p, err := l.Load(ctx, k)
	if err != nil || len(p.Items) == 0 {
		return nil, err
	}
	return p.Items[0], nil
}
