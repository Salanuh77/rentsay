package acceptance_test

import (
	"context"
	"fmt"
	"io"
	"testing"
)

func BenchmarkDirectorySearch(b *testing.B) {
	admin := testDatabase(b)
	w := world{}
	if err := w.open(context.Background(), admin); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := w.close(admin); err != nil {
			b.Error(err)
		}
	})
	if err := w.fixture(); err != nil {
		b.Fatal(err)
	}
	// A deterministic load fixture keeps timing independent of external datasets and the network.
	_, err := w.pool.Exec(w.ctx, `
 INSERT INTO landlords(identity_key,name,kind) SELECT 'load:'||n,'Portfolio '||n,'management organization' FROM generate_series(1,400) n;
 INSERT INTO properties(identity_key,address,city,state,zip,point) SELECT 'load:'||n,n||' Sample Avenue','Baltimore','MD','21201',ST_SetSRID(ST_MakePoint(-76.616+n%100*0.0001,39.293+n%160*0.0001),4326)::geography FROM generate_series(1,4000)n;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
 SELECT l.id,p.id,'test-md',p.identity_key,'manager','documented',1 FROM generate_series(1,4000)n JOIN landlords l ON l.identity_key='load:'||((n-1)%400+1) JOIN properties p ON p.identity_key='load:'||n;
 ANALYZE landlords; ANALYZE properties; ANALYZE relationships;
 `)
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct{ name, path string }{{"name", "/landlords?q=Portfolio+219&state=MD"}, {"address", "/landlords?q=147+Sample+Avenue&state=MD"}, {"nearby", "/landlords?lat=39.293&lon=-76.616&radius_km=1&limit=15"}} {
		b.Run(tc.name, func(b *testing.B) {
			u := w.server.URL + "/api" + tc.path
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					res, e := w.client.Get(u)
					if e != nil {
						b.Error(e)
						return
					}
					_, e = io.Copy(io.Discard, res.Body)
					res.Body.Close()
					if e != nil || res.StatusCode != 200 {
						b.Error(fmt.Errorf("HTTP %d, body read error %v", res.StatusCode, e))
						return
					}
				}
			})
		})
	}
}
