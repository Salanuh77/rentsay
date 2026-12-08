package registry

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io/fs"
)

//go:embed feeds.json states/*/*.json
var files embed.FS

type Feed struct {
	Fields                                                                                     map[string]string
	City, Scope                                                                                string
	ID, Layer, Title, External, Entity, Identifier, Role, Kind, Filter, Namespace, URL, Format string
	Priority                                                                                   int
}
type Source struct {
	State, Feed, Where string
	PublisherItem      string `json:"publisher_item"`
	PublisherModified  string `json:"publisher_modified"`
	Checked            string
	UpstreamRecords    int `json:"upstream_records"`
	Enabled            bool
	Definition         Feed
}

func (s Source) ID() string { return s.State + "/" + s.Feed }
func Load() ([]Source, error) {
	b, e := files.ReadFile("feeds.json")
	if e != nil {
		return nil, e
	}
	var defs []Feed
	if e = json.Unmarshal(b, &defs); e != nil {
		return nil, e
	}
	mapped := map[string]Feed{}
	for _, d := range defs {
		mapped[d.ID] = d
	}
	paths, e := fs.Glob(files, "states/*/*.json")
	if e != nil {
		return nil, e
	}
	var result []Source
	for _, path := range paths {
		b, e := files.ReadFile(path)
		if e != nil {
			return nil, e
		}
		var s Source
		if e = json.Unmarshal(b, &s); e != nil {
			return nil, e
		}
		d, ok := mapped[s.Feed]
		if !ok {
			return nil, fmt.Errorf("unknown feed %q", s.Feed)
		}
		s.Definition = d
		result = append(result, s)
	}
	return result, nil
}
func Sync(ctx context.Context, p *pgxpool.Pool) error {
	sources, e := Load()
	if e != nil {
		return e
	}
	tx, e := p.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	for _, s := range sources {
		_, e = tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::text::timestamptz,$10::text::date,$11)
 ON CONFLICT(id) DO UPDATE SET upstream_count=excluded.upstream_count,enabled=excluded.enabled,publisher_modified=excluded.publisher_modified,checked=excluded.checked,title=excluded.title,url=excluded.url,license_url=excluded.license_url,priority=excluded.priority`,
			s.ID(), s.State, s.Feed, s.Definition.Title, s.Definition.URL, s.PublisherItem, s.UpstreamRecords, s.Enabled, s.PublisherModified, s.Checked, s.Definition.Priority)
		if e != nil {
			return e
		}
		if s.Enabled {
			if _, e = tx.Exec(ctx, "INSERT INTO ingestion_jobs(source_id) VALUES($1) ON CONFLICT DO NOTHING", s.ID()); e != nil {
				return e
			}
		}
	}
	return tx.Commit(ctx)
}
