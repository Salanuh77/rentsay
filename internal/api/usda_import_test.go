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
	book := func() []byte {
		t.Helper()
		f := excelize.NewFile()
		defer f.Close()
		const sheet = "mfhd_active_projects"
		f.SetSheetName("Sheet1", sheet)
		cols := []string{"Report Date", "Project_Mfis_Id_Key", "Main_Address_Line1", "Main_Address_Line2", "Main_Address_Line3", "City", "State_Abbreviation", "Zip_Code", "Project_Size", "Management_Name", "Latitude", "Longitude"}
		var rows = [][]string{{"46343", "000000001", "12 OAK ST", "", "", "Sample", "MA", "01001", "20", manager, "42", "-71"}, {"46343", "000000002", "5 Maple RD", "", "", "Albany", "NY", "12201", "20", manager, "42.65", "-73.75"}}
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
}
