package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Salanuh77/landlord-atlas/internal/usdard"
	"github.com/xuri/excelize/v2"
)

func TestUSDANationalProjectReconciliation(t *testing.T) {
	p := sandboxDB(t)
	ctx := t.Context()
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES
 ('legacy','12 Oak Street','SAMPLE','MA','01001'),('wrong-state','12 Oak Street','SAMPLE','MD','01001')`)
	manager := "Sample Property LLC"
	count := "2"
	secondAddress := "5 Maple RD"
	book := func() []byte {
		t.Helper()
		f := excelize.NewFile()
		defer f.Close()
		const sheet = "mfhd_active_projects"
		f.SetSheetName("Sheet1", sheet)
		cols := []string{"Report Date", "Project_Mfis_Id_Key", "Main_Address_Line1", "Main_Address_Line2", "Main_Address_Line3", "City", "State_Abbreviation", "Zip_Code", "Project_Size", "Management_Name", "Latitude", "Longitude", "Project_Name", "Vacant_Units", "Total_1_Bedroom_Units", "Total_2_Bedroom_Units", "Total_3_Bedroom_Units", "Total_4_Bedroom_Units", "Total_5_Bedroom_Units", "Total_6_Bedroom_Units"}
		var rows = [][]string{{"46343", "000000001", "12 OAK ST", "", "", "Sample", "MA", "01001", "20", manager, "42", "-71", "Sample Apartments", count, "7", "12", "0", "0", "0", "0"}, {"46343", "000000002", secondAddress, "", "", "Albany", "NY", "12201", "20", manager, "42.65", "-73.75", "Maple Lodge", "3", "10", "10", "0", "0", "0", "0"}}
		for i, h := range cols {
			c, _ := excelize.ColumnNumberToName(i + 1)
			f.SetCellValue(sheet, c+"1", h)
			for j, row := range rows {
				f.SetCellValue(sheet, fmt.Sprintf("%s%d", c, j+2), row[i])
			}
		}
		b, e := f.WriteToBuffer()
		if e != nil {
			t.Fatal(e)
		}
		return b.Bytes()
	}
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.html" {
			fmt.Fprint(w, `<a href="files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-2026-11-17.xlsx">Active Projects</a>`)
			return
		}
		w.Write(book())
	}))
	defer h.Close()
	client := usdard.Client{HTTP: h.Client(), IndexURL: h.URL + "/index.html"}
	run := func() {
		t.Helper()
		r, e := usdard.Import(ctx, p, client, true)
		if e != nil || r.Reused != 1 || r.Published != 2 || r.States != 2 || r.Managers != 2 {
			t.Fatalf("USDA import %+v %v", r, e)
		}
	}
	run()
	run()
	manager = "Second management agent"
	run()
	var old, current, properties, registrations, listings int
	e := p.QueryRow(ctx, `SELECT count(*) FILTER(WHERE withdrawn_at IS NOT NULL),count(*) FILTER(WHERE withdrawn_at IS NULL AND role='manager'),(SELECT count(*) FROM properties),(SELECT count(*) FROM rental_registrations),(SELECT count(*) FROM rental_listings) FROM relationships`).Scan(&old, &current, &properties, &registrations, &listings)
	if e != nil || old != 2 || current != 2 || properties != 3 || registrations != 0 || listings != 0 {
		t.Fatalf("history=%d current=%d sites=%d registrations=%d listings=%d error=%v", old, current, properties, registrations, listings, e)
	}
	view := fetchFixture(t, New(p, Config{}), "/api/properties/1")
	var live int
	for _, v := range view["relationships"].([]any) {
		r := v.(map[string]any)
		if r["withdrawn_at"] == nil {
			live++
			if r["reviewable"] != true || r["role"] != "manager" || r["name"] != manager {
				t.Fatalf("public manager %+v", r)
			}
		}
	}
	if live != 1 {
		t.Fatalf("expected one reviewable current manager, got %d", live)
	}

	handler := New(p, Config{})
	facts := view["usda_projects"].([]any)
	if len(facts) != 1 {
		t.Fatalf("facts: %v", facts)
	}
	f := facts[0].(map[string]any)
	if f["total_units"] != float64(20) || f["vacant_units"] != float64(2) || f["project_id"] != "000000001" || f["project_name"] != "Sample Apartments" || f["report_date"] != "2026-11-17" || len(f["unit_mix"].([]any)) != 2 || f["source_url"] != h.URL+"/files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-2026-11-17.xlsx" {
		t.Fatalf("wrong reported facts: %v", f)
	}
	if len(fetchFixture(t, handler, "/api/properties/2")["usda_projects"].([]any)) != 0 {
		t.Fatal("facts leaked to a different state")
	}
	// Simulate the first scheduled run after upgrading an already-current catalog.
	sqlFixture(t, p, "DELETE FROM usda_project_facts")
	if refreshed, err := usdard.Import(ctx, p, client, false); err != nil || !refreshed.Changed {
		t.Fatalf("missing facts not filled: %+v %v", refreshed, err)
	}
	if unchanged, err := usdard.Import(ctx, p, client, false); err != nil || unchanged.Changed {
		t.Fatalf("unnecessary second refresh: %+v %v", unchanged, err)
	}
	sqlFixture(t, p, `INSERT INTO source_records(source_id,external_id,property_id,hash,seen_run) SELECT source_id,'000000099',property_id,'fixture',1 FROM usda_project_facts WHERE property_id=1;
 INSERT INTO usda_project_facts SELECT '000000099',source_id,property_id,state,report_date,'Second building',total_units,1,unit_mix FROM usda_project_facts WHERE property_id=1;`)
	first := fetchFixture(t, handler, "/api/usda-projects?limit=1")
	if first["next_cursor"] != float64(1) || len(first["items"].([]any)) != 1 || len(first["items"].([]any)[0].(map[string]any)["usda_projects"].([]any)) != 2 {
		t.Fatalf("project duplication/page: %v", first)
	}
	last := fetchFixture(t, handler, "/api/usda-projects?limit=1&cursor=1")
	if last["next_cursor"] != nil || len(last["items"].([]any)) != 1 || last["items"].([]any)[0].(map[string]any)["state"] != "NY" {
		t.Fatalf("last page: %v", last)
	}
	ma := fetchFixture(t, handler, "/api/usda-projects?state=ma")
	if len(ma["items"].([]any)) != 1 || ma["next_cursor"] != nil {
		t.Fatalf("state limit: %v", ma)
	}
	for _, invalid := range []string{"state=ZZ", "limit=0", "limit=101", "cursor=-1", "cursor=wrong"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/api/usda-projects?"+invalid, nil))
		if response.Code != 400 {
			t.Fatalf("%s: %d", invalid, response.Code)
		}
	}
	count = "0"
	run()
	if len(fetchFixture(t, handler, "/api/usda-projects?state=MA")["items"].([]any)) != 0 {
		t.Fatal("withdrawn project or zero count still in positive results")
	}
	refreshed := fetchFixture(t, handler, "/api/properties/1")["usda_projects"].([]any)
	if len(refreshed) != 1 || refreshed[0].(map[string]any)["vacant_units"] != float64(0) {
		t.Fatal("zero count must remain on property")
	}
	secondAddress = "6 Willow Rd"
	if updated, err := usdard.Import(ctx, p, client, true); err != nil || updated.Published != 1 {
		t.Fatalf("unresolved address: %+v %v", updated, err)
	}
	if len(fetchFixture(t, handler, "/api/usda-projects")["items"].([]any)) != 0 {
		t.Fatal("address mismatch retained stale facts")
	}
}
