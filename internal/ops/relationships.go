package ops

import (
	"crypto/sha256"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

func sourceURL(raw string) bool {
	u, e := url.ParseRequestURI(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && len(raw) <= 1800
}

var zipFormat = regexp.MustCompile(`^[0-9]{5}(-[0-9]{4})?$`)

func (s service) representative(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Account  int64 `json:"account_id"`
		Landlord int64 `json:"landlord_id"`
		Approved *bool
		Reason   string
	}
	if e := payload(r, &in); e != nil {
		return e
	}
	if in.Approved == nil || !reason(in.Reason) || in.Account <= 0 || in.Landlord <= 0 {
		return fault{422, "Provide an account, profile, verification decision and reason."}
	}
	ctx := r.Context()
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if *in.Approved {
		_, e = tx.Exec(ctx, "INSERT INTO verified_representatives(account_id,landlord_id) VALUES($1,$2) ON CONFLICT DO NOTHING", in.Account, in.Landlord)
	} else {
		_, e = tx.Exec(ctx, "DELETE FROM verified_representatives WHERE account_id=$1 AND landlord_id=$2", in.Account, in.Landlord)
	}
	if e != nil {
		return e
	}
	if e = audit(ctx, tx, "representative", in.Landlord, fmt.Sprintf("account %d approved %t: %s", in.Account, *in.Approved, in.Reason)); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 200, map[string]bool{"approved": *in.Approved})
}

// Staff can resolve a profile/correction case using a public source and an explicit role.
func (s service) relationship(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		RequestID                                           int64 `json:"request_id"`
		LandlordID                                          int64 `json:"landlord_id"`
		PropertyID                                          int64 `json:"property_id"`
		Replaces                                            int64
		Name, Kind, Role, Address, City, State, Zip, Reason string
		SourceTitle                                         string `json:"source_title"`
		SourceURL                                           string `json:"source_url"`
		From                                                string `json:"effective_from"`
		To                                                  string `json:"effective_to"`
	}
	if e := payload(r, &in); e != nil {
		return e
	}
	roles := map[string]bool{"owner": true, "landlord": true, "manager": true, "recorded owner": true, "leasing agent": true, "housing authority": true}
	kinds := map[string]bool{"LLC": true, "individual": true, "corporation": true, "management organization": true, "recorded owner": true, "leasing agent": true, "housing authority": true}
	if in.RequestID <= 0 || !roles[in.Role] || !sourceURL(in.SourceURL) || !reason(in.Reason) || strings.TrimSpace(in.SourceTitle) == "" {
		return fault{422, "A case, landlord role, public source and decision reason are required."}
	}
	for _, v := range []string{in.From, in.To} {
		if v != "" {
			if _, e := time.Parse(time.DateOnly, v); e != nil {
				return fault{422, "Use YYYY-MM-DD for effective dates."}
			}
		}
	}
	if in.From != "" && in.To != "" && in.From > in.To {
		return fault{422, "Effective end precedes start."}
	}
	ctx := r.Context()
	tx, e := s.api.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var subject *int64
	if e = tx.QueryRow(ctx, "SELECT landlord_id FROM moderation_reports WHERE id=$1 AND kind IN('profile','correction','dispute') AND status='open' FOR UPDATE", in.RequestID).Scan(&subject); e != nil {
		return e
	}
	if subject != nil && in.LandlordID != *subject {
		return fault{422, "Select the profile named by this case."}
	}
	if in.LandlordID == 0 {
		if !kinds[in.Kind] || strings.TrimSpace(in.Name) == "" || len(in.Name) > 200 {
			return fault{422, "Provide the verified party's public name and kind."}
		}
		if e = tx.QueryRow(ctx, "INSERT INTO landlords(identity_key,name,kind) VALUES($1,$2,$3) RETURNING id", "reviewed:"+uuid.NewString(), strings.TrimSpace(in.Name), in.Kind).Scan(&in.LandlordID); e != nil {
			return e
		}
	}
	if in.PropertyID == 0 {
		if strings.TrimSpace(in.Address) == "" || strings.TrimSpace(in.City) == "" || !zipFormat.MatchString(in.Zip) {
			return fault{422, "Provide the rental property's street, city and ZIP."}
		}
		var covered bool
		if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sources WHERE state=$1)", in.State).Scan(&covered); e != nil {
			return e
		}
		if !covered {
			return fault{422, "Unknown state."}
		}
		if e = tx.QueryRow(ctx, "INSERT INTO properties(identity_key,address,city,state,zip) VALUES($1,$2,$3,$4,$5) RETURNING id", "reviewed:"+uuid.NewString(), in.Address, in.City, in.State, in.Zip).Scan(&in.PropertyID); e != nil {
			return e
		}
	} else {
		if e = tx.QueryRow(ctx, "SELECT state FROM properties WHERE id=$1", in.PropertyID).Scan(&in.State); e != nil {
			return e
		}
	}
	if in.Replaces != 0 {
		tag, err := tx.Exec(ctx, "UPDATE relationships SET withdrawn_at=now() WHERE id=$1 AND property_id=$2 AND withdrawn_at IS NULL", in.Replaces, in.PropertyID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fault{409, "The replaced relationship must be current and at this property."}
		}
	}
	source := fmt.Sprintf("reviewed/%s/%x", in.State, sha256.Sum256([]byte(in.SourceURL)))
	_, e = tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES($1,$2,'reviewed',$3,$4,$4,1,false,now(),current_date,99) ON CONFLICT(id) DO NOTHING`, source, in.State, in.SourceTitle, in.SourceURL)
	if e != nil {
		return e
	}
	var record int64
	e = tx.QueryRow(ctx, `INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from,effective_to) VALUES($1,$2,$3,$4,$5,'verified',1,nullif($6,'')::date,nullif($7,'')::date) RETURNING id`, in.LandlordID, in.PropertyID, source, fmt.Sprint(in.RequestID), in.Role, in.From, in.To).Scan(&record)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "UPDATE moderation_reports SET status='resolved' WHERE id=$1", in.RequestID); e != nil {
		return e
	}
	if e = audit(ctx, tx, "reviewed relationship", record, in.Reason); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 201, map[string]int64{"id": record, "landlord_id": in.LandlordID, "property_id": in.PropertyID})
}
