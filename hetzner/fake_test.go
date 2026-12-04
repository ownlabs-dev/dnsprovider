package hetzner

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeAPI imitates the zone endpoints of the Hetzner Cloud API, as
// described in its OpenAPI document (docs.hetzner.cloud/cloud.spec.json):
// record sets with values as given, actions that are "running" until
// polled once, pages of two sets to exercise paging.
type fakeAPI struct {
	t     *testing.T
	token string

	mu       sync.Mutex
	zones    map[string]map[string]*rrset // zone -> "name/TYPE"
	actions  map[int64]int                // polls left until success
	nextID   int64
	requests []string
	failNext int // status for the next write, then reset
}

func newFake(t *testing.T, zones ...string) (*fakeAPI, *httptest.Server) {
	f := &fakeAPI{t: t, token: "secret-token", zones: map[string]map[string]*rrset{}, actions: map[int64]int{}}
	for _, z := range zones {
		f.zones[z] = map[string]*rrset{
			"@/SOA": {Name: "@", Type: "SOA", Records: []record{{Value: "hydrogen.ns.hetzner.com. dns.hetzner.com. 1 86400 10800 3600000 3600"}}},
			"@/NS":  {Name: "@", Type: "NS", TTL: i64(3600), Records: []record{{Value: "hydrogen.ns.hetzner.com."}, {Value: "oxygen.ns.hetzner.com."}}},
		}
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func i64(v int64) *int64 { return &v }

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		f.fail(w, http.StatusUnauthorized, "unauthorized", "unable to authenticate")
		return
	}
	if r.Method != http.MethodGet && f.failNext != 0 {
		status := f.failNext
		f.failNext = 0
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "0")
			f.fail(w, status, "rate_limit_exceeded", "slow down")
			return
		}
		f.fail(w, status, "server_error", "boom")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/zones":
		if r.URL.Query().Get("mode") != "primary" {
			f.t.Errorf("zones listed without mode=primary")
		}
		var names []string
		for z := range f.zones {
			names = append(names, z)
		}
		slices.Sort(names)
		var zs []zone
		for _, n := range names {
			zs = append(zs, zone{Name: n, Mode: "primary"})
		}
		f.page(w, r, "zones", zs)
	case len(parts) == 3 && parts[0] == "zones" && parts[1] == "actions" && r.Method == http.MethodGet:
		id, _ := strconv.ParseInt(parts[2], 10, 64)
		left, ok := f.actions[id]
		if !ok {
			f.fail(w, http.StatusNotFound, "not_found", "action not found")
			return
		}
		status := "success"
		if left > 0 {
			f.actions[id] = left - 1
			status = "running"
		}
		f.json(w, http.StatusOK, map[string]any{"action": action{ID: id, Status: status}})
	case len(parts) >= 3 && parts[0] == "zones" && parts[2] == "rrsets":
		sets, ok := f.zones[parts[1]]
		if !ok {
			f.fail(w, http.StatusNotFound, "not_found", "zone not found")
			return
		}
		f.rrsets(w, r, sets, parts[3:])
	default:
		f.fail(w, http.StatusNotFound, "not_found", "no route "+r.Method+" "+r.URL.Path)
	}
}

func (f *fakeAPI) rrsets(w http.ResponseWriter, r *http.Request, sets map[string]*rrset, rest []string) {
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		keys := make([]string, 0, len(sets))
		for k := range sets {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		list := make([]rrset, 0, len(keys))
		for _, k := range keys {
			list = append(list, *sets[k])
		}
		f.page(w, r, "rrsets", list)
	case len(rest) == 0 && r.Method == http.MethodPost:
		var in rrset
		if !f.decode(w, r, &in) {
			return
		}
		if in.Name == "" || in.Type == "" || len(in.Records) == 0 || strings.HasSuffix(in.Name, ".") {
			f.fail(w, http.StatusUnprocessableEntity, "invalid_input", "invalid input")
			return
		}
		k := in.Name + "/" + in.Type
		for other := range sets {
			n, typ, _ := strings.Cut(other, "/")
			if n == in.Name && typ != in.Type && (typ == "CNAME" || in.Type == "CNAME") {
				f.fail(w, http.StatusUnprocessableEntity, "invalid_input", "CNAME cannot coexist with other records")
				return
			}
		}
		if _, exists := sets[k]; exists {
			f.fail(w, http.StatusConflict, "uniqueness_error", "rrset exists")
			return
		}
		sets[k] = &in
		f.json(w, http.StatusCreated, map[string]any{"rrset": in, "action": f.action()})
	case len(rest) >= 2:
		k := rest[0] + "/" + rest[1]
		set, exists := sets[k]
		if !exists {
			f.fail(w, http.StatusNotFound, "not_found", "rrset not found")
			return
		}
		switch {
		case len(rest) == 2 && r.Method == http.MethodDelete:
			delete(sets, k)
			f.json(w, http.StatusCreated, map[string]any{"action": f.action()})
		case len(rest) == 4 && rest[3] == "set_records" && r.Method == http.MethodPost:
			var in struct {
				Records []record `json:"records"`
			}
			if !f.decode(w, r, &in) {
				return
			}
			set.Records = in.Records
			f.json(w, http.StatusCreated, map[string]any{"action": f.action()})
		case len(rest) == 4 && rest[3] == "change_ttl" && r.Method == http.MethodPost:
			var in struct {
				TTL *int64 `json:"ttl"`
			}
			if !f.decode(w, r, &in) {
				return
			}
			set.TTL = in.TTL
			f.json(w, http.StatusCreated, map[string]any{"action": f.action()})
		default:
			f.fail(w, http.StatusNotFound, "not_found", "no route")
		}
	default:
		f.fail(w, http.StatusNotFound, "not_found", "no route")
	}
}

func (f *fakeAPI) action() action {
	f.nextID++
	f.actions[f.nextID] = 1
	return action{ID: f.nextID, Status: "running"}
}

// page answers with two items per page.
func (f *fakeAPI) page(w http.ResponseWriter, r *http.Request, key string, items any) {
	b, _ := json.Marshal(items)
	var all []json.RawMessage
	_ = json.Unmarshal(b, &all)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const per = 2
	start := min((page-1)*per, len(all))
	end := min(start+per, len(all))
	var next *int
	if end < len(all) {
		n := page + 1
		next = &n
	}
	f.json(w, http.StatusOK, map[string]any{
		key:    all[start:end],
		"meta": map[string]any{"pagination": map[string]any{"page": page, "per_page": per, "next_page": next}},
	})
}

func (f *fakeAPI) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		f.fail(w, http.StatusBadRequest, "json_error", fmt.Sprint(err))
		return false
	}
	return true
}

func (f *fakeAPI) fail(w http.ResponseWriter, status int, code, msg string) {
	f.json(w, status, map[string]any{"error": map[string]any{"code": code, "message": msg, "details": nil}})
}

func (f *fakeAPI) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
