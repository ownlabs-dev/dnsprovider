package desec

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeAPI imitates the deSEC endpoints the provider uses, as documented at
// desec.readthedocs.io: domains, record sets with cursor pages (two per
// page here, 500 at deSEC) and atomic bulk PATCH, where empty records
// delete a set and a new set needs a TTL of at least the domain's minimum.
type fakeAPI struct {
	t     *testing.T
	token string

	mu      sync.Mutex
	minTTL  int64
	domains map[string]map[string]rrset // domain -> "subname/TYPE"
	patches int
	per     int
}

func newFake(t *testing.T, domains ...string) (*fakeAPI, *httptest.Server) {
	f := &fakeAPI{t: t, token: "secret-token", minTTL: 3600, domains: map[string]map[string]rrset{}, per: 2}
	for _, d := range domains {
		f.domains[d] = map[string]rrset{
			"/NS": {Subname: "", Type: "NS", TTL: 3600, Records: []string{"ns1.desec.io.", "ns2.desec.org."}},
		}
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Token "+f.token {
		f.json(w, http.StatusUnauthorized, map[string]any{"detail": "Invalid token."})
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case len(parts) == 1 && parts[0] == "domains" && r.Method == http.MethodGet:
		var names []string
		for d := range f.domains {
			names = append(names, d)
		}
		slices.Sort(names)
		var out []domain
		for _, n := range names {
			out = append(out, domain{Name: n, MinimumTTL: f.minTTL})
		}
		f.page(w, r, out)
	case len(parts) >= 2 && parts[0] == "domains":
		sets, ok := f.domains[parts[1]]
		if !ok {
			f.json(w, http.StatusNotFound, map[string]any{"detail": "Not found."})
			return
		}
		switch {
		case len(parts) == 2 && r.Method == http.MethodGet:
			f.json(w, http.StatusOK, domain{Name: parts[1], MinimumTTL: f.minTTL})
		case len(parts) == 3 && parts[2] == "rrsets" && r.Method == http.MethodGet:
			keys := make([]string, 0, len(sets))
			for k := range sets {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			var list []rrset
			for _, k := range keys {
				list = append(list, sets[k])
			}
			f.page(w, r, list)
		case len(parts) == 3 && parts[2] == "rrsets" && r.Method == http.MethodPatch:
			f.patch(w, r, sets)
		default:
			f.json(w, http.StatusNotFound, map[string]any{"detail": "Not found."})
		}
	default:
		f.json(w, http.StatusNotFound, map[string]any{"detail": "Not found."})
	}
}

func (f *fakeAPI) patch(w http.ResponseWriter, r *http.Request, sets map[string]rrset) {
	var in []map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		f.json(w, http.StatusBadRequest, map[string]any{"detail": err.Error()})
		return
	}
	next := map[string]rrset{}
	for k, v := range sets {
		next[k] = v
	}
	errs := make([]map[string]any, len(in))
	failed := false
	for i, raw := range in {
		errs[i] = map[string]any{}
		var s rrset
		var hasTTL bool
		for field, v := range raw {
			switch field {
			case "subname":
				_ = json.Unmarshal(v, &s.Subname)
			case "type":
				_ = json.Unmarshal(v, &s.Type)
			case "ttl":
				hasTTL = true
				_ = json.Unmarshal(v, &s.TTL)
			case "records":
				_ = json.Unmarshal(v, &s.Records)
			default:
				errs[i][field] = []string{"Unknown field."}
				failed = true
			}
		}
		if s.Subname == "@" {
			errs[i]["subname"] = []string{"@ is not accepted."}
			failed = true
			continue
		}
		k := s.Subname + "/" + s.Type
		old, exists := next[k]
		if len(s.Records) == 0 {
			delete(next, k)
			continue
		}
		for _, rec := range s.Records {
			if (s.Type == "MX" || s.Type == "CNAME" || s.Type == "NS") && !strings.HasSuffix(rec, ".") {
				errs[i]["records"] = []string{"Hostname must be fully qualified."}
				failed = true
			}
			if s.Type == "TXT" && !strings.HasPrefix(rec, `"`) {
				errs[i]["records"] = []string{"TXT content must be quoted."}
				failed = true
			}
		}
		if !hasTTL {
			if !exists {
				errs[i]["ttl"] = []string{"This field is required for new RRsets."}
				failed = true
				continue
			}
			s.TTL = old.TTL
		}
		if s.TTL < f.minTTL || s.TTL > 86400 {
			errs[i]["ttl"] = []string{"Ensure this value is greater than or equal to " + strconv.FormatInt(f.minTTL, 10) + "."}
			failed = true
		}
		next[k] = s
	}
	if failed {
		f.json(w, http.StatusBadRequest, errs)
		return
	}
	f.patches++
	for k := range sets {
		delete(sets, k)
	}
	for k, v := range next {
		sets[k] = v
	}
	f.json(w, http.StatusOK, []rrset{})
}

// page answers with cursor pages and a Link header, like deSEC.
func (f *fakeAPI) page(w http.ResponseWriter, r *http.Request, items any) {
	b, _ := json.Marshal(items)
	var all []json.RawMessage
	_ = json.Unmarshal(b, &all)
	if _, ok := r.URL.Query()["cursor"]; !ok && len(all) > f.per {
		f.json(w, http.StatusBadRequest, map[string]any{"detail": "Pagination required."})
		return
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
	start = min(start, len(all))
	end := min(start+f.per, len(all))
	if end < len(all) {
		w.Header().Set("Link", `<http://`+r.Host+r.URL.Path+`?cursor=>; rel="first", <http://`+r.Host+r.URL.Path+`?cursor=`+strconv.Itoa(end)+`>; rel="next"`)
	}
	f.json(w, http.StatusOK, all[start:end])
}

func (f *fakeAPI) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
