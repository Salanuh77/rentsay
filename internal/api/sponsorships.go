package api

import (
	"encoding/json"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

type sponsorLead struct {
	BusinessName string `json:"business_name"`
	Email        string `json:"email"`
	City         string `json:"city"`
	State        string `json:"state"`
	Website      string `json:"website"`
	Note         string `json:"note"`
}

func validSponsorURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	return len(raw) <= 1800 && err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
func validSponsorState(s string) bool {
	return len(s) == 2 && strings.Contains(stateCodes, " "+s+" ")
}
func (s *Server) sponsorInquiry(w http.ResponseWriter, r *http.Request) error {
	var d sponsorLead
	if err := read(r, &d); err != nil {
		return err
	}
	d.State = strings.ToUpper(strings.TrimSpace(d.State))
	d.BusinessName = strings.TrimSpace(d.BusinessName)
	d.Email = strings.TrimSpace(d.Email)
	d.City = strings.TrimSpace(d.City)
	d.Website = strings.TrimSpace(d.Website)
	email, err := mail.ParseAddress(d.Email)
	if err != nil || email.Address != d.Email || len(d.Email) > 254 || !textLength(d.BusinessName, 1, 160) || !textLength(d.City, 0, 100) || !validSponsorState(d.State) || !textLength(d.Note, 0, 2000) || (d.Website != "" && !validSponsorURL(d.Website)) {
		return bad("Provide a business name, email and state. Website links must use HTTPS.")
	}
	if err := s.allow(r.Context(), "sponsor-inquiry", s.peer(r), 6, time.Hour); err != nil {
		return err
	}
	_, err = s.DB.Exec(r.Context(), `INSERT INTO sponsorship_inquiries(business_name,email,city,state,website,note) VALUES($1,$2,$3,$4,$5,$6)`, d.BusinessName, d.Email, d.City, d.State, d.Website, strings.TrimSpace(d.Note))
	if err != nil {
		return err
	}
	return send(w, 201, obj{"status": "received"})
}

func (s *Server) activeSponsors(w http.ResponseWriter, r *http.Request) error {
	area := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("state")))
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	if area == "" {
		return send(w, 200, obj{"items": []obj{}})
	}
	if !validSponsorState(area) || !textLength(city, 0, 100) {
		return bad("Invalid campaign area.")
	}
	rows, err := s.DB.Query(r.Context(), `SELECT jsonb_build_object('id',id,'business_name',business_name,'city',city,'state',state,'website',website,'click_url','/api/sponsorships/'||id||'/visit') FROM sponsorships WHERE stopped_at IS NULL AND (now() AT TIME ZONE 'UTC')::date BETWEEN starts_on AND ends_on AND state=$1 AND (city='' OR lower(city)=lower($2)) ORDER BY random() LIMIT 1`, area, city)
	if err != nil {
		return err
	}
	items, err := jsonRows(rows)
	if err != nil {
		return err
	}
	return send(w, 200, obj{"items": items})
}

func (s *Server) visitSponsor(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var website string
	err = s.DB.QueryRow(r.Context(), `SELECT website FROM sponsorships WHERE id=$1 AND stopped_at IS NULL AND (now() AT TIME ZONE 'UTC')::date BETWEEN starts_on AND ends_on`, id).Scan(&website)
	if err != nil {
		return err
	}
	if r.Method == "GET" && !strings.Contains(strings.ToLower(r.Header.Get("Sec-Purpose")+r.Header.Get("Purpose")), "prefetch") {
		if _, err = s.DB.Exec(r.Context(), `UPDATE sponsorships SET outbound_visits=outbound_visits+1 WHERE id=$1`, id); err != nil {
			return err
		}
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, website, http.StatusFound)
	return nil
}

func (s *Server) sponsorLeads(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT to_jsonb(l) FROM sponsorship_inquiries l ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return err
	}
	items, err := jsonRows(rows)
	if err != nil {
		return err
	}
	return send(w, 200, obj{"items": items})
}

func (s *Server) recordSponsor(w http.ResponseWriter, r *http.Request) error {
	var d struct {
		InquiryID    int64  `json:"inquiry_id"`
		BusinessName string `json:"business_name"`
		Website      string `json:"website"`
		State        string `json:"state"`
		City         string `json:"city"`
		InvoiceRef   string `json:"invoice_ref"`
		PaidCents    int    `json:"paid_cents"`
		StartsOn     string `json:"starts_on"`
		EndsOn       string `json:"ends_on"`
	}
	if err := read(r, &d); err != nil {
		return err
	}
	start, e1 := time.Parse(time.DateOnly, d.StartsOn)
	end, e2 := time.Parse(time.DateOnly, d.EndsOn)
	d.City = strings.TrimSpace(d.City)
	d.BusinessName = strings.TrimSpace(d.BusinessName)
	d.InvoiceRef = strings.TrimSpace(d.InvoiceRef)
	if e1 != nil || e2 != nil || end.Before(start) || !validSponsorURL(d.Website) || !validSponsorState(d.State) || d.InquiryID < 1 || !textLength(d.BusinessName, 1, 160) || !textLength(d.City, 0, 100) || !textLength(d.InvoiceRef, 1, 120) || d.PaidCents <= 0 || d.PaidCents > 2147483647 {
		return bad("Provide a paid invoice, approved HTTPS website, area and campaign dates.")
	}
	var id int64
	err := s.DB.QueryRow(r.Context(), `INSERT INTO sponsorships(inquiry_id,business_name,website,city,state,invoice_ref,paid_cents,starts_on,ends_on) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, d.InquiryID, d.BusinessName, d.Website, d.City, d.State, d.InvoiceRef, d.PaidCents, start, end).Scan(&id)
	if err != nil {
		return err
	}
	return send(w, 201, obj{"id": id})
}
func (s *Server) stopSponsor(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	res, err := s.DB.Exec(r.Context(), `UPDATE sponsorships SET stopped_at=coalesce(stopped_at,now()) WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return failure{404, "Campaign not found."}
	}
	return send(w, 200, obj{"status": "stopped"})
}
func (s *Server) listSponsorCampaigns(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT to_jsonb(s) FROM sponsorships s ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return err
	}
	items, err := jsonRows(rows)
	if err != nil {
		return err
	}
	return send(w, 200, obj{"items": items})
}

func (s *Server) sponsorLeadDetails(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var body json.RawMessage
	err = s.DB.QueryRow(r.Context(), "SELECT to_jsonb(i) FROM sponsorship_inquiries i WHERE id=$1", id).Scan(&body)
	if err != nil {
		return err
	}
	return send(w, 200, body)
}
