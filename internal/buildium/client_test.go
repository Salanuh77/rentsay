package buildium

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (m mockTransport) RoundTrip(req *http.Request) (*http.Response, error) { return m(req) }

func response(body, total string) *http.Response {
	h := make(http.Header)
	if total != "" {
		h.Set("X-Total-Count", total)
	}
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body))}
}
func row(property, unit int) string {
	return fmt.Sprintf(`{"Property":{"Id":%d,"Address":{"State":"ma","Country":"UnitedStates"}},"Unit":{"Id":%d,"UnitNumber":" 4B ","UnitBedrooms":"Studio","UnitBathrooms":"OnePointFiveBath","MarketRent":4200,"Description":"skip"},"Rent":1234.5600,"Deposit":999,"RentalApplicationUrl":"skip","Contact":{"Name":"skip"}}`, property, unit)
}
func page(n int) string {
	list := make([]string, n)
	for i := range list {
		list[i] = row(2, i+1)
	}
	return "[" + strings.Join(list, ",") + "]"
}

func TestFetchApprovedProperties(t *testing.T) {
	calls := 0
	c := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "api.buildium.com" || r.URL.Path != "/v1/rentals/units/listings" || r.Body != nil || r.Header.Get("x-buildium-client-id") != "test-id" || r.Header.Get("x-buildium-client-secret") != "test-secret" || r.Header.Get("Cookie") != "" {
			t.Fatal("invalid listing request")
		}
		q := r.URL.Query()
		if len(q) != 5 || q.Get("entitytype") != "Property" || q.Get("limit") != strconv.Itoa(pageSize) || q.Get("orderby") != "Unit.Id asc" {
			t.Fatal(q)
		}
		switch q.Get("entityid") + ":" + q.Get("offset") {
		case "2:0":
			return response(page(pageSize), strconv.Itoa(pageSize+1)), nil
		case "2:" + strconv.Itoa(pageSize):
			return response("["+row(2, pageSize+1)+"]", strconv.Itoa(pageSize+1)), nil
		case "8:0":
			return response("[]", "0"), nil
		default:
			t.Fatalf("unapproved request: %v", q)
			return nil, nil
		}
	})}
	got, err := Fetch(context.Background(), c, "test-id", "test-secret", []int{2, 8})
	if err != nil || len(got) != pageSize+1 || calls != 3 {
		t.Fatalf("rows=%d calls=%d err=%v", len(got), calls, err)
	}
	first := got[0]
	if first.PropertyID != 2 || first.UnitID != 1 || first.State != "MA" || first.UnitLabel != "4B" || *first.Bedrooms != 0 || *first.Bathrooms != 1.5 || *first.RentCents != 123456 || strings.Contains(fmt.Sprint(first), "skip") {
		t.Fatal(first)
	}
	if c.CheckRedirect != nil || c.Timeout != 0 {
		t.Fatal("mutated shared HTTP client")
	}
}

func TestFetchRejectsIncompleteOrInvalidSnapshots(t *testing.T) {
	one := "[" + row(2, 1) + "]"
	for _, tc := range []struct{ name, body, total string }{
		{"missing count", "[]", ""}, {"negative", "[]", "-1"}, {"empty body", "", "0"}, {"null", "null", "0"}, {"short", one, "2"}, {"extra", one, "0"}, {"trailing", one + "[]", "1"},
		{"wrong property", "[" + row(99, 1) + "]", "1"}, {"empty unit", "[" + row(2, 0) + "]", "1"}, {"duplicate", "[" + row(2, 1) + "," + row(2, 1) + "]", "2"},
		{"out of order", "[" + row(2, 3) + "," + row(2, 1) + "]", "2"}, {"missing location", strings.Replace(one, "ma", "", 1), "1"},
		{"conflicting states", strings.Replace(one, `"UnitNumber"`, `"Address":{"State":"TX"},"UnitNumber"`, 1), "1"},
		{"outside US", strings.Replace(one, "UnitedStates", "Canada", 1), "1"}, {"null asking rent", strings.Replace(one, "1234.5600", "null", 1), "1"},
		{"subcent", strings.Replace(one, "1234.5600", "1.019", 1), "1"}, {"negative rent", strings.Replace(one, "1234.5600", "-1", 1), "1"},
		{"invalid layout", strings.Replace(one, "Studio", "Unsupported", 1), "1"}, {"missing property", `[{"Rent":1,"Unit":{"Id":1}}]`, "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) { return response(tc.body, tc.total), nil })}
			rows, err := Fetch(context.Background(), c, "test", "secret", []int{2})
			if err == nil || rows != nil {
				t.Fatalf("invalid snapshot accepted: %v", rows)
			}
		})
	}
}

func TestFetchDiscardsEarlierPages(t *testing.T) {
	for _, mode := range []string{"changed total", "overlap", "rate limit", "duplicate header", "network error", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			c := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return response(page(pageSize), strconv.Itoa(pageSize+1)), nil
				}
				resp := response("["+row(2, pageSize+1)+"]", strconv.Itoa(pageSize+1))
				switch mode {
				case "changed total":
					return response("[]", strconv.Itoa(pageSize)), nil
				case "overlap":
					return response("["+row(2, 1)+"]", strconv.Itoa(pageSize+1)), nil
				case "duplicate header":
					resp.Header.Add("X-Total-Count", strconv.Itoa(pageSize+1))
				case "network error":
					return nil, errors.New("do not expose test-secret")
				case "rate limit":
					resp.StatusCode = 429
				case "redirect":
					resp.StatusCode = 302
					resp.Header.Set("Location", "https://example.org/other")
				}
				return resp, nil
			})}
			rows, err := Fetch(context.Background(), c, "test", "test-secret", []int{2})
			if rows != nil || err == nil || calls != 2 || strings.Contains(err.Error(), "test-secret") {
				t.Fatalf("calls=%d err=%v rows=%v", calls, err, rows)
			}
		})
	}
}

func TestFetchValidatesScopeBeforeRequest(t *testing.T) {
	c := &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })}
	for _, ids := range [][]int{nil, {1, 0}, {-1}, {2, 2}} {
		if _, err := Fetch(context.Background(), c, "test", "test", ids); err == nil {
			t.Fatal(ids)
		}
	}
	if _, err := Fetch(context.Background(), c, "test", "", []int{2}); err == nil {
		t.Fatal("empty credentials accepted")
	}
}

func TestFetchUnknownCountsAndExplicitEmpty(t *testing.T) {
	c := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("entityid") == "8" {
			return response("[]", "0"), nil
		}
		return response(`[{"Property":{"Id":2},"Unit":{"Id":5,"Address":{"State":"NY"},"UnitBedrooms":"NineBedPlus","UnitBathrooms":"FivePlusBath"},"Rent":0}]`, "1"), nil
	})}
	rows, err := Fetch(context.Background(), c, "test", "test", []int{2})
	if err != nil || len(rows) != 1 || rows[0].State != "NY" || rows[0].Bedrooms != nil || rows[0].Bathrooms != nil || *rows[0].RentCents != 0 {
		t.Fatal(rows, err)
	}
	empty, err := Fetch(context.Background(), c, "test", "test", []int{8})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal(empty, err)
	}
}
