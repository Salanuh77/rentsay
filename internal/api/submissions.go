package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type proposal struct {
	LandlordID *int64 `json:"landlord_id,omitempty"`
	PropertyID *int64 `json:"property_id,omitempty"`
	Name       string `json:"name,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Address    string `json:"address,omitempty"`
	City       string `json:"city,omitempty"`
	State      string `json:"state,omitempty"`
	ZIP        string `json:"zip,omitempty"`
	Role       string `json:"role,omitempty"`
	SourceURL  string `json:"source_url,omitempty"`
	Details    string `json:"details,omitempty"`
}

var zipPattern = regexp.MustCompile(`^[0-9]{5}(-[0-9]{4})?$`)
var entityKinds = map[string]bool{"individual": true, "corporation": true, "LLC": true, "housing authority": true, "management organization": true, "recorded owner": true, "leasing agent": true}
var relationRoles = map[string]bool{"owner": true, "manager": true, "housing authority": true, "leasing agent": true, "recorded owner": true, "landlord": true}

func (v proposal) hasLandlord() bool { return v.LandlordID != nil || v.Name != "" }
func (v proposal) hasProperty() bool { return v.PropertyID != nil || v.Address != "" }
func (v *proposal) normalize() error {
	for _, field := range []*string{&v.Name, &v.Kind, &v.Address, &v.City, &v.State, &v.ZIP, &v.Role, &v.SourceURL, &v.Details} {
		*field = strings.TrimSpace(*field)
	}
	v.State = strings.ToUpper(v.State)
	for _, field := range []*string{&v.Name, &v.Address, &v.City} {
		*field = strings.Join(strings.Fields(*field), " ")
	}
	if v.LandlordID != nil && (*v.LandlordID < 1 || v.Name != "" || v.Kind != "") {
		return bad("Choose an existing landlord or enter its public name and kind.")
	}
	if v.PropertyID != nil && (*v.PropertyID < 1 || v.Address != "" || v.City != "" || v.State != "" || v.ZIP != "") {
		return bad("Choose an existing property or enter its rental address.")
	}
	if v.Name != "" || v.Kind != "" {
		if !textLength(v.Name, 1, 200) || !entityKinds[v.Kind] {
			return bad("Provide a public name and valid entity kind.")
		}
	}
	if v.Address != "" || v.City != "" || v.State != "" || v.ZIP != "" {
		if !textLength(v.Address, 1, 200) || !textLength(v.City, 1, 100) || len(v.State) != 2 || !strings.Contains(stateCodes, " "+v.State+" ") || !zipPattern.MatchString(v.ZIP) {
			return bad("Provide the rental address, city, state and ZIP.")
		}
	}
	if !v.hasLandlord() && !v.hasProperty() {
		return bad("Provide a landlord or rental property.")
	}
	if v.hasLandlord() && v.hasProperty() && !relationRoles[v.Role] {
		return bad("Choose the documented relationship role.")
	}
	if v.Role != "" && !relationRoles[v.Role] {
		return bad("Unknown relationship role.")
	}
	if !v.hasLandlord() && v.Role != "" {
		return bad("A property-only submission has no landlord role.")
	}
	if v.SourceURL != "" {
		source, e := url.ParseRequestURI(v.SourceURL)
		if e != nil || source.Scheme != "https" || source.Hostname() == "" || source.User != nil || !textLength(v.SourceURL, 1, 1800) {
			return bad("Supply a public HTTPS evidence URL.")
		}
	}
	if !textLength(v.Details, 0, 2000) {
		return bad("Limit supporting details to 2,000 characters.")
	}
	return nil
}
func (s *Server) submitDirectory(w http.ResponseWriter, r *http.Request) error {
	account, e := s.AccountID(r)
	if e != nil {
		return e
	}
	var v proposal
	if e = read(r, &v); e != nil {
		return e
	}
	if e = v.normalize(); e != nil {
		return e
	}
	payload, e := json.Marshal(v)
	if e != nil {
		return e
	}
	digest := sha256.Sum256(payload)
	ctx := r.Context()
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	// A single account row lock serializes retries without throttling an already accepted proposal.
	if _, e = tx.Exec(ctx, "SELECT id FROM accounts WHERE id=$1 FOR UPDATE", account); e != nil {
		return e
	}
	var id int64
	var status string
	e = tx.QueryRow(ctx, "SELECT id,status FROM directory_submissions WHERE account_id=$1 AND fingerprint=$2", account, digest[:]).Scan(&id, &status)
	if e == nil {
		return send(w, 200, obj{"id": id, "status": status})
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	// Keep the limit in this transaction to avoid a second pool connection while holding the account lock.
	var recent int
	if e = tx.QueryRow(ctx, "SELECT count(*) FROM directory_submissions WHERE account_id=$1 AND created_at>now()-interval '24 hours'", account).Scan(&recent); e != nil {
		return e
	}
	if recent >= 15 {
		return failure{429, "Daily directory submission limit reached."}
	}
	if e = checkReferences(ctx, tx, v.LandlordID, v.PropertyID); e != nil {
		return e
	}
	if e = tx.QueryRow(ctx, "INSERT INTO directory_submissions(account_id,fingerprint,proposal) VALUES($1,$2,$3) RETURNING id", account, digest[:], payload).Scan(&id); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return send(w, 201, obj{"id": id, "status": "pending"})
}
func checkReferences(ctx context.Context, tx pgx.Tx, landlord, property *int64) error {
	var valid bool
	e := tx.QueryRow(ctx, `SELECT ($1::bigint IS NULL OR EXISTS(SELECT FROM directory_landlords WHERE id=$1))
 AND ($2::bigint IS NULL OR EXISTS(SELECT FROM properties WHERE id=$2))`, landlord, property).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return invalid("A selected record no longer exists.")
	}
	return nil
}
func (s *Server) pendingSubmissions(w http.ResponseWriter, r *http.Request) error {
	var after int64
	var e error
	if raw := r.URL.Query().Get("after"); raw != "" {
		after, e = idValue(raw)
		if e != nil {
			return e
		}
	}
	rows, e := s.DB.Query(r.Context(), `SELECT ds.proposal || jsonb_build_object('id',ds.id,'status',ds.status,'handle',a.handle,'created_at',ds.created_at)
 FROM directory_submissions ds JOIN accounts a ON a.id=ds.account_id WHERE ds.status='pending' AND ds.id>$1 ORDER BY ds.id LIMIT 50`, after)
	if e != nil {
		return e
	}
	items, e := jsonRows(rows)
	if e != nil {
		return e
	}
	return send(w, 200, obj{"items": items})
}
func (s *Server) submissionProof(w http.ResponseWriter, r *http.Request) error {
	id, e := idParam(r)
	if e != nil {
		return e
	}
	var raw json.RawMessage
	e = s.DB.QueryRow(r.Context(), `SELECT jsonb_build_object('id',id,'provenance','Community submission','landlord_id',landlord_id,'property_id',property_id,'role',proposal->'role','source_url',proposal->'source_url','approved_at',decided_at)
 FROM directory_submissions WHERE id=$1 AND status='approved'`, id).Scan(&raw)
	if e != nil {
		return e
	}
	return send(w, 200, raw)
}

type decision struct {
	Status          string `json:"status"`
	Reason          string `json:"reason"`
	LandlordID      *int64 `json:"landlord_id,omitempty"`
	PropertyID      *int64 `json:"property_id,omitempty"`
	ConfirmDistinct bool   `json:"confirm_distinct,omitempty"`
}

func (s *Server) decideSubmission(w http.ResponseWriter, r *http.Request) error {
	id, e := idParam(r)
	if e != nil {
		return e
	}
	var d decision
	if e = read(r, &d); e != nil {
		return e
	}
	d.Reason = strings.TrimSpace(d.Reason)
	if (d.Status != "approved" && d.Status != "rejected") || !textLength(d.Reason, 3, 1000) {
		return bad("Choose approved or rejected and explain the decision (3–1,000 characters).")
	}
	ctx := r.Context()
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var v proposal
	var prior string
	var land, property, link *int64
	if e = tx.QueryRow(ctx, "SELECT proposal,status,landlord_id,property_id,relationship_id FROM directory_submissions WHERE id=$1 FOR UPDATE", id).Scan(&v, &prior, &land, &property, &link); e != nil {
		return e
	}
	result := func() obj {
		return obj{"id": id, "status": d.Status, "landlord_id": land, "property_id": property, "relationship_id": link}
	}
	if prior != "pending" {
		landlordChanged := d.LandlordID != nil && (land == nil || *d.LandlordID != *land)
		propertyChanged := d.PropertyID != nil && (property == nil || *d.PropertyID != *property)
		if prior != d.Status || landlordChanged || propertyChanged {
			return failure{409, "This submission already has a different decision."}
		}
		return send(w, 200, result())
	}
	if d.Status == "approved" {
		if (d.LandlordID != nil && !v.hasLandlord()) || (d.PropertyID != nil && !v.hasProperty()) {
			return bad("Choose only entities included in the proposal.")
		}
		if d.LandlordID != nil {
			v.LandlordID = d.LandlordID
		}
		if d.PropertyID != nil {
			v.PropertyID = d.PropertyID
		}
		if e = checkReferences(ctx, tx, v.LandlordID, v.PropertyID); e != nil {
			return e
		}
		land, e = resolveLandlord(ctx, tx, id, v, d.ConfirmDistinct)
		if e != nil {
			return e
		}
		property, e = resolveProperty(ctx, tx, v)
		if e != nil {
			return e
		}
		if land != nil && property != nil {
			link, e = recordCommunityLink(ctx, tx, id, *land, *property, v)
			if e != nil {
				return e
			}
		}
	}
	_, e = tx.Exec(ctx, `UPDATE directory_submissions SET status=$2,reason=$3,landlord_id=$4,property_id=$5,relationship_id=$6,decided_at=now() WHERE id=$1`, id, d.Status, d.Reason, land, property, link)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "INSERT INTO moderation_audit(operation,target,reason)VALUES($1,$2,$3)", "submission."+d.Status, id, d.Reason)
	if e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return send(w, 200, result())
}
func resolveLandlord(ctx context.Context, tx pgx.Tx, id int64, v proposal, distinct bool) (*int64, error) {
	if v.LandlordID != nil || v.Name == "" {
		return v.LandlordID, nil
	}
	if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(lower($1),701))", v.Name); e != nil {
		return nil, e
	}
	if !distinct {
		var exists bool
		if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM landlords WHERE lower(name)=lower($1))", v.Name).Scan(&exists); e != nil {
			return nil, e
		}
		if exists {
			return nil, failure{409, "A profile already uses this name. Select its ID or confirm a distinct identity."}
		}
	}
	var result int64
	e := tx.QueryRow(ctx, "INSERT INTO landlords(identity_key,name,kind) VALUES($1,$2,$3) RETURNING id", "community:"+strconv.FormatInt(id, 10), v.Name, v.Kind).Scan(&result)
	return &result, e
}
func resolveProperty(ctx context.Context, tx pgx.Tx, v proposal) (*int64, error) {
	if v.PropertyID != nil || v.Address == "" {
		return v.PropertyID, nil
	}
	address := strings.Join(strings.Fields(v.Address), " ")
	city := strings.Join(strings.Fields(v.City), " ")
	fingerprint := sha256.Sum256([]byte(strings.ToLower(strings.Join([]string{address, city, v.State, v.ZIP[:5]}, "\x00"))))
	key := fmt.Sprintf("community:%x", fingerprint)
	if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,702))", key); e != nil {
		return nil, e
	}
	var found []int64
	e := tx.QueryRow(ctx, `SELECT ARRAY(SELECT id FROM properties WHERE lower(address)=lower($1) AND lower(city)=lower($2) AND state=$3 AND left(zip,5)=$4 ORDER BY id LIMIT 2)`, address, city, v.State, v.ZIP[:5]).Scan(&found)
	if e != nil {
		return nil, e
	}
	if len(found) > 1 {
		return nil, failure{409, "Several property records match this address. Select a property ID."}
	}
	if len(found) == 1 {
		return &found[0], nil
	}
	var result int64
	e = tx.QueryRow(ctx, "INSERT INTO properties(identity_key,address,city,state,zip) VALUES($1,$2,$3,$4,$5) RETURNING id", key, address, city, v.State, v.ZIP).Scan(&result)
	return &result, e
}
func recordCommunityLink(ctx context.Context, tx pgx.Tx, id, landlord, property int64, v proposal) (*int64, error) {
	// Serializing this specific pair keeps corroborating submissions from producing duplicate public edges.
	pair := fmt.Sprintf("%d/%d/%s", landlord, property, v.Role)
	if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,703))", pair); e != nil {
		return nil, e
	}
	var result int64
	e := tx.QueryRow(ctx, `SELECT id FROM relationships WHERE landlord_id=$1 AND property_id=$2 AND role=$3 AND verification='submitted' AND withdrawn_at IS NULL AND (effective_to IS NULL OR effective_to>=current_date) ORDER BY id LIMIT 1`, landlord, property, v.Role).Scan(&result)
	if e == nil {
		return &result, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	publicPath := fmt.Sprintf("/api/submissions/%d", id)
	source := fmt.Sprintf("community/%d", id)
	evidence := v.SourceURL
	if evidence == "" {
		evidence = publicPath
	}
	_, e = tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 SELECT $1,state,'community','Community submission',$2,$3,0,false,now(),current_date,99 FROM properties WHERE id=$4`, source, evidence, publicPath, property)
	if e != nil {
		return nil, e
	}
	e = tx.QueryRow(ctx, `INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)VALUES($1,$2,$3,$4,$5,'submitted',0.5) RETURNING id`, landlord, property, source, strconv.FormatInt(id, 10), v.Role).Scan(&result)
	return &result, e
}
