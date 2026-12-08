package api

import "testing"

func TestRepresentativePropertySourceAndLocation(t *testing.T) {
	db := sandboxDB(t)
	h := New(db, Config{})
	sqlFixture(t, db, `
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES('s','NY','test','Rental register','https://example.org/register','https://example.org/terms',20,true,now(),current_date,1);
 INSERT INTO landlords(identity_key,name,kind) SELECT 'owner'||n,'Resident property subject '||n,'individual' FROM generate_series(1,10)n;
 INSERT INTO properties(identity_key,address,city,state,zip,point)
 SELECT 'parcel'||n,CASE WHEN n=9 THEN 'P.O. Box 123' ELSE n||' Garden Road' END,'New York','NY','10001',
 CASE WHEN n IN (1,2,11,12) THEN NULL WHEN n=10 THEN ST_SetSRID(ST_MakePoint(0,0),4326)::geography ELSE ST_SetSRID(ST_MakePoint(-73.98,40.75),4326)::geography END FROM generate_series(1,12)n;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from,effective_to,withdrawn_at) VALUES
 (1,1,'s','1A','owner','documented',1,NULL,NULL,NULL),(1,3,'s','1B','owner','verified',1,NULL,NULL,NULL),
 (2,2,'s','2A','manager','documented',1,NULL,NULL,NULL),(3,4,'s','3A','owner','documented',1,NULL,current_date-1,NULL),
 (4,5,'s','4A','owner','documented',1,current_date+1,NULL,NULL),(5,6,'s','5A','owner','submitted',1,NULL,NULL,NULL),
 (6,7,'s','6A','manager','verified',1,NULL,NULL,now()),(7,8,'s','7A','leasing agent','documented',1,NULL,NULL,NULL),
 (8,9,'s','8A','owner','documented',1,NULL,NULL,NULL),(9,10,'s','9A','owner','documented',1,NULL,NULL,NULL),
 (10,11,'s','10A','owner','documented',1,NULL,NULL,NULL),(10,12,'s','10B','owner','documented',1,NULL,NULL,NULL);
 INSERT INTO nyc_hpd_parcels(property_id,bbl,status) VALUES (3,1000010001,'matched'),(12,2000010001,'pending');`)
	rows := fetchFixture(t, h, "/api/landlords?state=NY&limit=20")["items"].([]any)
	if len(rows) != 10 {
		t.Fatalf("ranking set changed, got %d owners", len(rows))
	}
	for _, v := range rows {
		x := v.(map[string]any)
		id := int(x["id"].(float64))
		site, ok := x["representative_property"].(map[string]any)
		if id >= 3 && id <= 8 {
			if ok {
				t.Fatalf("ineligible subject %d obtained site %+v", id, site)
			}
			continue
		}
		if !ok || site["relationship_status"] != "current" || site["source_url"] != "https://example.org/register" || site["address"] == "" {
			t.Fatalf("missing site or provenance %+v", x)
		}
		switch id {
		case 1:
			if site["id"] != float64(3) || site["lat"] != 40.75 || site["lon"] != -73.98 || site["coordinate_precision"] != "tax_lot" || site["nyc_bbl"] != "1000010001" {
				t.Fatalf("wrong current parcel %+v", site)
			}
		case 2, 9:
			if site["id"] != map[int]float64{2: 2, 9: 10}[id] || site["lat"] != nil || site["lon"] != nil || site["coordinate_precision"] != nil || site["nyc_bbl"] != nil {
				t.Fatalf("address-only candidate %+v", site)
			}
		case 10:
			if site["id"] != float64(12) || site["lat"] != nil || site["nyc_bbl"] != "2000010001" {
				t.Fatalf("unmapped official parcel %+v", site)
			}
		}
	}
	sqlFixture(t, db, `
 INSERT INTO property_photo_sync(publisher) VALUES('fixture');
 INSERT INTO property_photos(property_id,publisher,external_key,address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at)
 SELECT id,'fixture','image',address,city,state,zip,'https://example.org/photo','https://example.org/publisher','https://example.org/site','CC BY','https://example.org/license','Artist','Exterior',now() FROM properties WHERE id=1;`)
	first := fetchFixture(t, h, "/api/landlords?has_photo=1")["items"].([]any)[0].(map[string]any)
	if first["photo_property"].(map[string]any)["id"] != float64(1) || first["representative_property"].(map[string]any)["id"] != float64(1) {
		t.Fatalf("licensed image did not retain the current property %+v", first)
	}
}
