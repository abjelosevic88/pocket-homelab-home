package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-home/internal/config"
)

// recordsLinks starts Home behind a fake Core whose pcx_<who>_<records|export>
// tokens are Pocket Insights links (pocket:records / move:export) acting for alice@ or bob@.
func recordsLinks(t *testing.T) *app {
	t.Helper()
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v1/auth/introspect" {
			io.WriteString(w, `{}`)
			return
		}
		var in struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		parts := strings.SplitN(strings.TrimPrefix(in.Token, "pcx_"), "_", 2)
		scope := ""
		if len(parts) == 2 {
			scope = map[string]string{"records": core.ScopeRecords, "export": core.ScopeMoveExport}[parts[1]]
		}
		if scope == "" {
			io.WriteString(w, `{"active":false}`)
			return
		}
		email := parts[0] + "@example.com"
		fmt.Fprintf(w, `{"active":true,"kind":"delegated","scope":%q,"audience":"home","user":{"id":1,"sub":%q,"email":%q,"name":%q,"role":"member"},"app":{"id":12,"slug":"insights","name":"Pocket Insights"}}`, scope, email, email, parts[0])
	}))
	t.Cleanup(coreSrv.Close)
	return newApp(t, func(c *config.Config) { c.CoreURL = coreSrv.URL })
}

// recordsAnswer reads the route as that token.
func (a *app) recordsAnswer(tok string) (core.RecordList, string) {
	a.t.Helper()
	code, raw := a.raw(tok, "GET", core.RecordsPath, nil)
	if code != 200 {
		a.t.Fatalf("GET %s → %d %s", core.RecordsPath, code, raw)
	}
	var out core.RecordList
	if err := json.Unmarshal(raw, &out); err != nil {
		a.t.Fatal(err)
	}
	return out, string(raw)
}

func TestRecordsContract(t *testing.T) {
	a := recordsLinks(t)
	ctx := context.Background()
	const private = "PRIVATE-c0ffee"
	al, bo := a.seed(a.alice), a.seed(a.bob)
	pl := a.ok(a.alice, "POST", "/api/v1/plants", map[string]any{"home_id": mustNum(al["home"]), "name": "Monstera", "room": "Hall", "notes": private})
	plant := id(pl)
	// fill every listed field, and put private things where they must not go out
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE homes SET kind = 'house', year_built = 1978, area_m2 = 120.5, address = ?, notes = ?, money_tag = ? WHERE id = ?`, []any{"12 " + private + " Street", private, private, al["home"]}},
		{`UPDATE things SET brand = 'Vaillant', model = 'ecoTEC plus', serial = ?, installed_on = '2019-05-01', purchased_on = '2019-04-20', price = 189000, vendor = 'Heating shop',
			warranty_until = '2024-05-01', manual_url = ?, inventory_id = 31, notes = ? WHERE id = ?`, []any{private, "https://example.com/" + private, private, al["thing"]}},
		{`UPDATE pros SET company = 'Marko Plumbing', phone = ?, email = ?, website = ?, notes = ?, rating = 5, contact_id = 44 WHERE id = ?`,
			[]any{"+387 61 " + private, private + "@example.com", "https://" + private, private, al["pro"]}},
		{`UPDATE jobs SET pro_id = ?, plant_id = ?, care = 'water', est_cost = 12000, last_done = '2025-11-20', done_count = 3, paused = 1, finished_at = '2026-01-02',
			task_id = 77, notes = ? WHERE id = ?`, []any{al["pro"], plant, private, al["job"]}},
		{`UPDATE records SET job_id = ?, pro_id = ?, plant_id = ?, money_tx_id = 901, notes = ? WHERE id = ?`, []any{al["job"], al["pro"], plant, private, al["record"]}},
	} {
		if _, err := a.st.DB.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}

	out, raw := a.recordsAnswer("pcx_alice_records")
	if out.Format != "pocket-records/1" || out.Meta["schema_version"] != "1" || !out.Filtered || !out.Full || out.Meta["app"] != "pocket-home" {
		t.Fatalf("answer: %+v", out)
	}
	seen, filled, ids := map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, c := range out.Changes {
		if seen[c.Kind] == nil {
			seen[c.Kind], ids[c.Kind], filled[c.Kind] = map[string]bool{}, map[string]bool{}, map[string]bool{}
		}
		ids[c.Kind][c.ID] = true
		for _, p := range core.RecordPaths(c.Record) {
			seen[c.Kind][p] = true
		}
		for k, v := range c.Record.(map[string]any) {
			if v != nil && v != "" {
				filled[c.Kind][k] = true
			}
		}
	}
	for kind, fields := range a.s.records().Contract() {
		for _, f := range fields {
			if !seen[kind][f] || !filled[kind][f] {
				t.Errorf("%s.%s is listed but not sent with a value", kind, f)
			}
		}
	}
	// only Alice's
	for kind, key := range map[string]string{"home": "home", "thing": "thing", "pro": "pro", "job": "job", "record": "record"} {
		if !ids[kind][al[key]] || ids[kind][bo[key]] {
			t.Errorf("%s: %v (alice %s, bob %s)", kind, ids[kind], al[key], bo[key])
		}
	}
	for _, bad := range []string{private, "address", "notes", "serial", "manual_url", "phone", "email", "website", "money_tag", "attachments"} {
		if strings.Contains(raw, bad) {
			t.Errorf("%q went out: %s", bad, raw)
		}
	}
	// the log entry carries its thing's room
	for _, c := range out.Changes {
		if rec := c.Record.(map[string]any); c.Kind == "record" && c.ID == al["record"] && (rec["room"] != "Cellar" || rec["category"] != "heating" || rec["cost"] != float64(9800) || rec["currency"] != "EUR") {
			t.Errorf("record: %v", rec)
		}
	}

	// pocket:records reaches the route and nothing else; move:export does not reach it
	for _, c := range []struct {
		tok, method, path string
		want              int
	}{
		{"pcx_alice_records", "GET", core.RecordsPath, 200},
		{"pcx_alice_records", "GET", "/api/v1/export.json", 403},
		{"pcx_alice_records", "GET", "/api/v1/export.csv", 403},
		{"pcx_alice_records", "GET", core.PortablePath, 403},
		{"pcx_alice_records", "GET", "/api/v1/records", 403},
		{"pcx_alice_records", "GET", "/api/v1/homes", 403},
		{"pcx_alice_records", "GET", "/api/v1/pocket/search?q=boiler", 403},
		{"pcx_alice_export", "GET", core.RecordsPath, 403},
		{"pcx_alice_export", "GET", "/api/v1/export.json", 200},
		{"pcx_nobody", "GET", core.RecordsPath, 401},
	} {
		if code, body := a.raw(c.tok, c.method, c.path, nil); code != c.want {
			t.Errorf("%s %s %s → %d, want %d (%s)", c.tok, c.method, c.path, code, c.want, body)
		}
	}
	if code, _ := a.raw("pcx_alice_records", "POST", core.RecordsPath, nil); code == 200 {
		t.Error("POST reached the records route")
	}
	// a person signed in reads their own
	if got, _ := a.recordsAnswer(a.bob); got.Meta["count"].(float64) != 5 {
		t.Errorf("bob: %v", got.Meta)
	}
}

func TestRecordsOffer(t *testing.T) {
	a, fc := newCapApp(t)
	if err := a.s.registerWithCore(context.Background()); err != nil {
		t.Fatal(err)
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	offers, _ := fc.manifest["offers"].([]any)
	for _, o := range offers {
		if o.(map[string]any)["scope"] == core.ScopeRecords {
			return
		}
	}
	t.Fatalf("no pocket:records offer in %v", offers)
}
