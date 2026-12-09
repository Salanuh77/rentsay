package usdard

import (
	"bytes"
	"fmt"
	"github.com/xuri/excelize/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func workbook(t *testing.T, columns []string, data []map[string]string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	if e := f.SetSheetName("Sheet1", sheet); e != nil {
		t.Fatal(e)
	}
	for n, k := range columns {
		col, _ := excelize.ColumnNumberToName(n + 1)
		if e := f.SetCellValue(sheet, col+"1", k); e != nil {
			t.Fatal(e)
		}
		for i, row := range data {
			if e := f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, i+2), row[k]); e != nil {
				t.Fatal(e)
			}
		}
	}
	b, e := f.WriteToBuffer()
	if e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func fixture() map[string]string {
	return map[string]string{"Report Date": "46343", "Project_Mfis_Id_Key": "000000001", "Latitude": "42.1", "Longitude": "-72.1", "Main_Address_Line1": "12 Maple St", "City": "Palmer", "State_Abbreviation": "MA", "Zip_Code": "01069", "Project_Size": "16", "Management_Name": "Maple LLC"}
}
func TestCurrentWorkbookFiltersAndPreservesOfficialIdentity(t *testing.T) {
	date := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	rows := []map[string]string{}
	base := fixture()
	base["Report Date"] = fmt.Sprint(int(date.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24))
	get := func(id string, edits map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range base {
			out[k] = v
		}
		out["Project_Mfis_Id_Key"] = id
		for k, v := range edits {
			out[k] = v
		}
		return out
	}
	rows = append(rows, base, base, get("000000002", map[string]string{"State_Abbreviation": "PR"}), get("000000003", map[string]string{"Main_Address_Line2": "PO BOX 12"}), get("000000004", map[string]string{"Management_Name": "", "Latitude": "0", "Zip_Code": "010691234"}), get("000000005", nil), get("000000005", map[string]string{"Main_Address_Line1": "14 Maple St"}))
	b := workbook(t, required, rows)
	s, e := parse(b, Release{Date: date})
	if e != nil || s.Total != 7 || s.Counts["MA"] != 6 || len(s.Records) != 2 {
		t.Fatalf("total=%d MA=%d eligible=%d %v", s.Total, s.Counts["MA"], len(s.Records), e)
	}
	for _, r := range s.Records {
		if r.ID == "000000001" && (r.Kind != "LLC" || r.Identity == "" || r.Lat == nil) || r.ID == "000000004" && (r.Manager != "" || r.Lat != nil || r.ZIP != "01069") {
			t.Fatalf("bad project %+v", r)
		}
	}
	if _, e := parse(b, Release{Date: date.Add(24 * time.Hour)}); e == nil {
		t.Fatal("accepted incorrect report date")
	}
	if _, e := parse(workbook(t, required[1:], rows), Release{Date: date}); e == nil {
		t.Fatal("accepted missing publisher column")
	}
	if _, e := parse(bytes.Repeat([]byte("bad"), 3), Release{Date: date}); e == nil {
		t.Fatal("accepted invalid workbook")
	}
}

func TestCurrentIndexChoosesNewestScopedWorkbook(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<a href="files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-2026-09-09.xlsx">Old</a>
 <a href="files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-2026-11-17.xlsx">Current</a>
 <a href="https://example.com/files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-2027-01-01.xlsx">External</a>`)
	}))
	defer h.Close()
	c := Client{HTTP: h.Client(), IndexURL: h.URL + "/data/index.html"}
	r, e := c.Release(t.Context())
	if e != nil || r.Date.Format(time.DateOnly) != "2026-11-17" || r.URL != h.URL+"/data/files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-2026-11-17.xlsx" {
		t.Fatalf("unexpected release %+v: %v", r, e)
	}
}

func TestProjectCountsPreserveZeroAndNeverInferUnreportedBedrooms(t *testing.T) {
	values := fixture()
	values["Project_Name"] = "Hillside Apartments"
	values["Total_1_Bedroom_Units"] = "8"
	values["Total_2_Bedroom_Units"] = "5"
	parseCounts := func() Record {
		t.Helper()
		r, ok := entry(func(k string) string { return values[k] }, "MA", "000000001")
		if !ok {
			t.Fatal("valid project was discarded")
		}
		return r
	}
	for _, raw := range []string{"", "-1", "unknown", "1.25", "17"} {
		values["Vacant_Units"] = raw
		got := parseCounts()
		if got.VacantUnits != nil || got.TotalUnits != 16 || got.ProjectName != "Hillside Apartments" || len(got.Mix) != 2 || got.Mix[0] != (BedroomGroup{1, 8}) || got.Mix[1] != (BedroomGroup{2, 5}) {
			t.Fatalf("incorrect counts for %q: %+v", raw, got)
		}
	}
	values["Vacant_Units"] = "0"
	zero := parseCounts()
	if zero.VacantUnits == nil || *zero.VacantUnits != 0 {
		t.Fatal("reported zero became unknown")
	}
	values["Vacant_Units"] = "16"
	full := parseCounts()
	if full.VacantUnits == nil || *full.VacantUnits != 16 || equal(zero, full) {
		t.Fatal("vacancy correction was lost")
	}
	for _, raw := range []string{"4", "-1", "bad"} {
		values["Total_6_Bedroom_Units"] = raw
		if len(parseCounts().Mix) != 0 {
			t.Fatalf("inconsistent mix with %q extra units was retained", raw)
		}
	}
}
