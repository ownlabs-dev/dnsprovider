package inwx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI imitates the INWX DomRobot JSON-RPC methods the provider uses:
// sign-in with a session cookie and optional two-factor unlock, and the
// nameserver methods with single records (names absolute without a
// trailing dot, MX and SRV priority in prio, TXT content unquoted). It
// follows what github.com/libdns/inwx sends and expects; INWX publishes no
// machine-readable description.
type fakeAPI struct {
	t        *testing.T
	user     string
	pass     string
	secret   string // two-factor secret, if any
	mu       sync.Mutex
	sessions map[string]bool // cookie -> unlocked
	nextSess int
	nextID   int
	domains  map[string][]fakeRecord
	calls    []string
	logouts  int
	clock    func() time.Time
	used     map[int64]bool // 30-second steps whose code was used
}

// fixedNow is the time both the fake and the provider in the tests use
// for two-factor codes.
var fixedNow = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

type fakeRecord struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Content string `json:"content"`
	TTL     int64  `json:"ttl"`
	Prio    int    `json:"prio"`
}

func newFake(t *testing.T, domains ...string) (*fakeAPI, *httptest.Server) {
	f := &fakeAPI{t: t, user: "user", pass: "pass", sessions: map[string]bool{}, domains: map[string][]fakeRecord{},
		clock: func() time.Time { return fixedNow }, used: map[int64]bool{}}
	for _, d := range domains {
		f.domains[d] = []fakeRecord{
			{ID: f.id(), Name: d, Type: "SOA", Content: "ns.inwx.de hostmaster.inwx.de 2026120401 10800 3600 604800 3600", TTL: 86400},
			{ID: f.id(), Name: d, Type: "NS", Content: "ns.inwx.de", TTL: 86400},
		}
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeAPI) id() int {
	f.nextID++
	return 1000 + f.nextID
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var req struct {
		Method string                     `json:"method"`
		Params map[string]json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.answer(w, 2400, "Command failed", nil)
		return
	}
	f.calls = append(f.calls, req.Method)
	str := func(k string) string {
		var s string
		_ = json.Unmarshal(req.Params[k], &s)
		return s
	}
	num := func(k string) int64 {
		var n int64
		_ = json.Unmarshal(req.Params[k], &n)
		return n
	}
	sess := ""
	if c, err := r.Cookie("domrobot"); err == nil {
		sess = c.Value
	}
	if req.Method == "account.login" {
		if str("user") != f.user || str("pass") != f.pass {
			f.answer(w, 2200, "Authentication error", nil)
			return
		}
		f.nextSess++
		sess = "s" + strconv.Itoa(f.nextSess)
		f.sessions[sess] = f.secret == ""
		http.SetCookie(w, &http.Cookie{Name: "domrobot", Value: sess, Path: "/"})
		tfa := "0"
		if f.secret != "" {
			tfa = "GOOGLE-AUTH"
		}
		f.answer(w, 1000, "Command completed successfully", map[string]any{"customerId": 1, "accountId": 1, "tfa": tfa})
		return
	}
	unlocked, ok := f.sessions[sess]
	if !ok {
		f.answer(w, 2200, "Authentication error", nil)
		return
	}
	if req.Method == "account.unlock" {
		now := f.clock()
		want, _ := totp(f.secret, now)
		if str("tan") != want || f.used[now.Unix()/30] {
			f.answer(w, 2200, "Authentication error", nil)
			return
		}
		f.used[now.Unix()/30] = true
		f.sessions[sess] = true
		f.answer(w, 1000, "Command completed successfully", nil)
		return
	}
	if !unlocked {
		f.answer(w, 2200, "Authentication error", nil)
		return
	}
	switch req.Method {
	case "account.logout":
		delete(f.sessions, sess)
		f.logouts++
		f.answer(w, 1500, "Command completed successfully; ending session", nil)
	case "nameserver.list":
		var names []string
		for d := range f.domains {
			names = append(names, d)
		}
		slices.Sort(names)
		page, limit := int(num("page")), int(num("pagelimit"))
		start := min((page-1)*limit, len(names))
		end := min(start+limit, len(names))
		var ds []map[string]any
		for _, n := range names[start:end] {
			ds = append(ds, map[string]any{"roId": 1, "domain": n, "type": "MASTER"})
		}
		f.answer(w, 1000, "Command completed successfully", map[string]any{"count": len(names), "domains": ds})
	case "nameserver.info":
		recs, ok := f.domains[str("domain")]
		if !ok {
			f.answer(w, 2303, "Object does not exist", nil)
			return
		}
		f.answer(w, 1000, "Command completed successfully", map[string]any{"roId": 1, "domain": str("domain"), "count": len(recs), "record": recs})
	case "nameserver.createRecord":
		d := str("domain")
		recs, ok := f.domains[d]
		if !ok {
			f.answer(w, 2303, "Object does not exist", nil)
			return
		}
		name := str("name")
		if strings.HasSuffix(name, ".") || name == "@" {
			f.answer(w, 2005, "Parameter value syntax error", nil)
			return
		}
		fq := d
		if name != "" {
			fq = name + "." + d
		}
		rec := fakeRecord{ID: f.id(), Name: fq, Type: str("type"), Content: str("content"), TTL: num("ttl"), Prio: int(num("prio"))}
		if rec.TTL < 300 || strings.HasSuffix(rec.Content, ".") && rec.Content != "." || rec.Type == "TXT" && strings.HasPrefix(rec.Content, `"`) {
			f.answer(w, 2005, "Parameter value syntax error", nil)
			return
		}
		for _, o := range recs {
			if o.Name == rec.Name && o.Type != rec.Type && (o.Type == "CNAME" || rec.Type == "CNAME") {
				f.answer(w, 2308, "Data management policy violation", nil)
				return
			}
		}
		if (rec.Type == "MX" || rec.Type == "SRV") && req.Params["prio"] == nil {
			f.answer(w, 2003, "Required parameter missing", nil)
			return
		}
		f.domains[d] = append(recs, rec)
		f.answer(w, 1000, "Command completed successfully", map[string]any{"id": rec.ID})
	case "nameserver.updateRecord", "nameserver.deleteRecord":
		var want id
		_ = json.Unmarshal(req.Params["id"], &want)
		for d, recs := range f.domains {
			for i, rec := range recs {
				if strconv.Itoa(rec.ID) != string(want) {
					continue
				}
				if req.Method == "nameserver.deleteRecord" {
					f.domains[d] = slices.Delete(recs, i, i+1)
				} else if t := num("ttl"); t != 0 {
					recs[i].TTL = t
				}
				f.answer(w, 1000, "Command completed successfully", nil)
				return
			}
		}
		f.answer(w, 2303, "Object does not exist", nil)
	default:
		f.answer(w, 2000, "Unknown command", nil)
	}
}

func (f *fakeAPI) answer(w http.ResponseWriter, code int, msg string, data any) {
	w.Header().Set("Content-Type", "application/json")
	out := map[string]any{"code": code, "msg": msg}
	if data != nil {
		out["resData"] = data
	}
	_ = json.NewEncoder(w).Encode(out)
}
