package cloudflare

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

// fakeAPI imitates the parts of the Cloudflare API the provider uses, as
// described in Cloudflare's OpenAPI document (github.com/cloudflare/
// api-schemas): zones, listing records in pages, and batches (deletes,
// patches, posts, in that order, all or nothing). SRV, CAA and TLSA are
// written with data and read back with data and a formatted content; MX
// with priority. Names are returned without a trailing dot.
type fakeAPI struct {
	t     *testing.T
	token string

	mu      sync.Mutex
	zones   map[string]string // name -> ID
	records map[string][]cfRecord
	nextID  int
	batches []batch
	perPage int
}

func newFake(t *testing.T, zones ...string) (*fakeAPI, *httptest.Server) {
	f := &fakeAPI{t: t, token: "secret-token", zones: map[string]string{}, records: map[string][]cfRecord{}, perPage: 3}
	for i, z := range zones {
		id := fmt.Sprintf("zone%d", i+1)
		f.zones[z] = id
		f.records[id] = []cfRecord{
			{ID: f.id(), Name: z, Type: "NS", Content: "ada.ns.cloudflare.com", TTL: 86400},
			{ID: f.id(), Name: "www." + z, Type: "A", Content: "198.51.100.7", TTL: 1, Proxied: ptr(true), Comment: "web"},
		}
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func ptr[T any](v T) *T { return &v }

func (f *fakeAPI) id() string {
	f.nextID++
	return fmt.Sprintf("rec%d", f.nextID)
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		f.fail(w, http.StatusBadRequest, 9109, "Invalid access token")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/zones":
		var names []string
		for n := range f.zones {
			if q := r.URL.Query().Get("name"); q == "" || q == n {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		var zs []zoneInfo
		for _, n := range names {
			zs = append(zs, zoneInfo{ID: f.zones[n], Name: n})
		}
		f.page(w, r, zs)
	case len(parts) >= 3 && parts[0] == "zones" && parts[2] == "dns_records":
		recs, ok := f.records[parts[1]]
		if !ok {
			f.fail(w, http.StatusNotFound, 7003, "Could not route to /zones/"+parts[1])
			return
		}
		switch {
		case len(parts) == 3 && r.Method == http.MethodGet:
			f.page(w, r, recs)
		case len(parts) == 4 && parts[3] == "batch" && r.Method == http.MethodPost:
			f.batch(w, r, parts[1])
		default:
			f.fail(w, http.StatusNotFound, 7000, "No route")
		}
	default:
		f.fail(w, http.StatusNotFound, 7000, "No route")
	}
}

func (f *fakeAPI) batch(w http.ResponseWriter, r *http.Request, zoneID string) {
	var b batch
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		f.fail(w, http.StatusBadRequest, 9207, err.Error())
		return
	}
	if b.size() > batchSize {
		f.fail(w, http.StatusBadRequest, 81059, "too many operations")
		return
	}
	f.batches = append(f.batches, b)
	recs := slices.Clone(f.records[zoneID])
	index := func(id string) int {
		return slices.IndexFunc(recs, func(r cfRecord) bool { return r.ID == id })
	}
	for _, d := range b.Deletes {
		i := index(d.ID)
		if i < 0 || d.Name != "" || d.Content != "" {
			f.fail(w, http.StatusBadRequest, 81044, "Record does not exist: "+d.ID)
			return
		}
		recs = slices.Delete(recs, i, i+1)
	}
	for _, p := range b.Patches {
		i := index(p.ID)
		if i < 0 {
			f.fail(w, http.StatusBadRequest, 81044, "Record does not exist: "+p.ID)
			return
		}
		if p.TTL != 0 {
			recs[i].TTL = p.TTL
		}
	}
	for _, p := range b.Posts {
		rec, err := f.post(p)
		if err != nil {
			f.fail(w, http.StatusBadRequest, 9000, err.Error())
			return
		}
		for _, o := range recs {
			if o.Name == rec.Name && o.Type == rec.Type && o.Content == rec.Content && eq(o.Priority, rec.Priority) {
				f.fail(w, http.StatusBadRequest, 81058, "An identical record already exists.")
				return
			}
			if o.Name == rec.Name && (o.Type == "CNAME") != (rec.Type == "CNAME") {
				f.fail(w, http.StatusBadRequest, 81053, "A CNAME record with that host already exists.")
				return
			}
		}
		recs = append(recs, rec)
	}
	f.records[zoneID] = recs
	f.json(w, http.StatusOK, map[string]any{"success": true, "errors": []any{}, "result": map[string]any{}})
}

func eq(a, b *uint16) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// post checks a new record like Cloudflare and stores it as Cloudflare
// returns it.
func (f *fakeAPI) post(p cfRecord) (cfRecord, error) {
	if p.ID != "" || p.Name == "" || strings.HasSuffix(p.Name, ".") || p.Type == "" {
		return p, fmt.Errorf("bad name or type in %+v", p)
	}
	if p.TTL != 1 && (p.TTL < 60 || p.TTL > 86400) {
		return p, fmt.Errorf("bad TTL %d", p.TTL)
	}
	if p.Proxied != nil && p.Type != "A" && p.Type != "AAAA" && p.Type != "CNAME" {
		return p, fmt.Errorf("proxied on %s", p.Type)
	}
	switch p.Type {
	case "MX":
		if p.Priority == nil || p.Content == "" {
			return p, fmt.Errorf("MX needs priority and content")
		}
	case "TXT":
		if !strings.HasPrefix(p.Content, `"`) {
			return p, fmt.Errorf("TXT content must be quoted strings: %s", p.Content)
		}
	case "SRV":
		var d srvData
		if json.Unmarshal(p.Data, &d) != nil || d.Target == "" {
			return p, fmt.Errorf("SRV needs data")
		}
		p.Content = fmt.Sprintf("%d %d %s", d.Weight, d.Port, d.Target)
		p.Priority = ptr(d.Priority)
	case "CAA":
		var d caaData
		if json.Unmarshal(p.Data, &d) != nil || d.Tag == "" {
			return p, fmt.Errorf("CAA needs data")
		}
		p.Content = fmt.Sprintf("%d %s %q", d.Flags, d.Tag, d.Value)
	case "TLSA":
		var d tlsaData
		if json.Unmarshal(p.Data, &d) != nil || d.Certificate == "" {
			return p, fmt.Errorf("TLSA needs data")
		}
		p.Content = fmt.Sprintf("%d %d %d %s", d.Usage, d.Selector, d.MatchingType, d.Certificate)
	default:
		if p.Content == "" || strings.HasSuffix(p.Content, ".") {
			return p, fmt.Errorf("bad content %q", p.Content)
		}
	}
	p.ID = f.id()
	return p, nil
}

func (f *fakeAPI) page(w http.ResponseWriter, r *http.Request, items any) {
	b, _ := json.Marshal(items)
	var all []json.RawMessage
	_ = json.Unmarshal(b, &all)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := f.perPage
	start := min((page-1)*per, len(all))
	end := min(start+per, len(all))
	total := (len(all) + per - 1) / per
	f.json(w, http.StatusOK, map[string]any{
		"success": true, "errors": []any{},
		"result":      all[start:end],
		"result_info": map[string]any{"page": page, "per_page": per, "total_pages": total, "count": end - start},
	})
}

func (f *fakeAPI) fail(w http.ResponseWriter, status, code int, msg string) {
	f.json(w, status, map[string]any{"success": false, "errors": []any{map[string]any{"code": code, "message": msg}}, "result": nil})
}

func (f *fakeAPI) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
