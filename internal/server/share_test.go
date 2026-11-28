package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-home/internal/config"
	"github.com/abjelosevic88/pocket-homelab-home/internal/store"
)

// fakeSpaces is a Pocket Core that answers /api/v1/spaces from a table the
// test changes: space:5 "Us two" is Alice and Bob; Carol is only in the
// household.
type fakeSpaces struct {
	mu     sync.Mutex
	us     []string // emails in space:5
	people []string // everyone on the box
}

func (f *fakeSpaces) answer(user string) []core.Space {
	f.mu.Lock()
	defer f.mu.Unlock()
	member := func(list []string) []core.SpaceMember {
		out := []core.SpaceMember{}
		for _, e := range list {
			n := strings.Title(strings.Split(e, "@")[0]) //nolint:staticcheck
			out = append(out, core.SpaceMember{Email: e, Name: n})
		}
		return out
	}
	out := []core.Space{{ID: "household", Name: "Everyone at home", Kind: "household", Members: member(f.people)}}
	for _, e := range f.us {
		if strings.EqualFold(e, user) {
			out = append(out, core.Space{ID: "space:5", Name: "Us two", Kind: "partner", Members: member(f.us)})
		}
	}
	return out
}

func newShareApp(t *testing.T) (*app, *fakeSpaces, string) {
	t.Helper()
	fs := &fakeSpaces{us: []string{"alice@example.com", "bob@example.com"}, people: []string{"alice@example.com", "bob@example.com", "carol@example.com"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/spaces" {
			_ = json.NewEncoder(w).Encode(fs.answer(r.URL.Query().Get("user")))
			return
		}
		io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	a := newApp(t, func(c *config.Config) { c.CoreURL = srv.URL })
	carol := &store.User{Email: "carol@example.com", Name: "Carol", Role: "member"}
	if err := a.st.CreateUser(context.Background(), carol); err != nil {
		t.Fatal(err)
	}
	tok, _, _ := a.st.CreateAPIToken(context.Background(), carol.ID, "t")
	a.ids["Carol"] = carol.ID
	return a, fs, tok
}

func homeIDs(l []any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, v := range l {
		m := v.(map[string]any)
		out[id(m)] = m
	}
	return out
}

func TestShareHomeWithSpace(t *testing.T) {
	a, fs, carol := newShareApp(t)
	alice := a.seed(a.alice)
	home := "/api/v1/homes/" + alice["home"]

	// "" stays with Alice
	if hs := homeIDs(a.list(a.bob, "/api/v1/homes")); len(hs) != 0 {
		t.Fatalf("bob sees homes before sharing: %v", hs)
	}
	a.expect(404, a.bob, "GET", home, nil)
	a.expect(404, a.bob, "GET", "/api/v1/things/"+alice["thing"], nil)
	a.expect(404, a.bob, "POST", "/api/v1/jobs/"+alice["job"]+"/done", map[string]any{})

	// a space Alice is not in is refused
	a.expect(400, a.alice, "PUT", home, map[string]any{"share": "space:9"})
	a.expect(400, a.alice, "PUT", home, map[string]any{"share": "nonsense"})
	h := a.ok(a.alice, "PUT", home, map[string]any{"share": "space:5"})
	if h["share"] != "space:5" || h["mine"] != true {
		t.Fatalf("saved home %v", h)
	}
	got := a.ok(a.alice, "GET", home, nil)
	if sw, _ := got["shared_with"].([]any); len(sw) != 1 || sw[0] != "Bob" {
		t.Fatalf("shared_with %v", got["shared_with"])
	}

	// Bob, in the space, sees the home and everything in it
	hs := homeIDs(a.list(a.bob, "/api/v1/homes"))
	sh, ok := hs[alice["home"]]
	if !ok || sh["mine"] != false || sh["owner_name"] != "Alice" || num(sh, "things") != 1 {
		t.Fatalf("bob's homes %v", hs)
	}
	a.ok(a.bob, "GET", home, nil)
	a.ok(a.bob, "GET", "/api/v1/things/"+alice["thing"], nil)
	a.ok(a.bob, "GET", "/api/v1/meters/"+alice["meter"], nil)
	if l := a.list(a.bob, "/api/v1/jobs"); len(l) != 1 {
		t.Fatalf("bob's upkeep %v", l)
	}
	if due := a.ok(a.bob, "GET", "/api/v1/due", nil); num(due["counts"].(map[string]any), "overdue") != 1 {
		t.Fatalf("bob's due %v", due)
	}
	if f := a.ok(a.bob, "GET", "/api/v1/search?q=boiler", nil); len(f["things"].([]any)) != 1 {
		t.Fatalf("bob's search %v", f)
	}
	if w := a.ok(a.bob, "GET", "/api/v1/pocket/widget", nil); len(items(t, w)) == 0 {
		t.Fatalf("bob's widget %v", w)
	}
	// Carol, not in the space, does not
	if hs := homeIDs(a.list(carol, "/api/v1/homes")); len(hs) != 0 {
		t.Fatalf("carol sees %v", hs)
	}
	a.expect(404, carol, "GET", home, nil)
	a.expect(404, carol, "GET", "/api/v1/jobs/"+alice["job"], nil)
	if f := a.ok(carol, "GET", "/api/v1/search?q=boiler", nil); len(f["things"].([]any)) != 0 {
		t.Fatalf("carol's search %v", f)
	}

	// Bob may not change the home, its share, or what is in it
	a.expect(403, a.bob, "PUT", home, map[string]any{"share": ""})
	a.expect(403, a.bob, "PUT", home, map[string]any{"name": "Mine now"})
	a.expect(403, a.bob, "DELETE", home, nil)
	a.expect(404, a.bob, "PUT", "/api/v1/things/"+alice["thing"], map[string]any{"name": "x"})
	a.expect(404, a.bob, "DELETE", "/api/v1/things/"+alice["thing"], nil)
	a.expect(404, a.bob, "DELETE", "/api/v1/jobs/"+alice["job"], nil)
	a.expect(404, a.bob, "POST", "/api/v1/jobs/"+alice["job"]+"/snooze", map[string]any{"days": 3})
	a.expect(404, a.bob, "DELETE", "/api/v1/meters/"+alice["meter"], nil)
	a.expect(403, a.bob, "DELETE", "/api/v1/records/"+alice["record"], nil)
	if got := a.ok(a.alice, "GET", home, nil)["home"].(map[string]any); got["share"] != "space:5" || got["name"] != "House" {
		t.Fatalf("home changed: %v", got)
	}

	// … but looks after it: upkeep done, a reading, a log entry
	done := a.ok(a.bob, "POST", "/api/v1/jobs/"+alice["job"]+"/done", map[string]any{"cost": 500, "money": true})
	rec := done["record"].(map[string]any)
	if rec["done_by_name"] != "Bob" || num(rec, "done_by") != float64(a.ids["Bob"]) || done["money"] != nil {
		t.Fatalf("done by bob: %v", done)
	}
	a.ok(a.bob, "POST", "/api/v1/meters/"+alice["meter"]+"/readings", map[string]any{"value": 1234.5})
	logged := a.ok(a.bob, "POST", "/api/v1/records", map[string]any{"home_id": num(h, "id"), "title": "Swept the chimney", "pro_id": mustInt(alice["pro"])})["record"].(map[string]any)
	if logged["pro_id"] != nil || logged["done_by_name"] != "Bob" {
		t.Fatalf("bob's entry %v", logged)
	}
	// it is in Alice's log, with who did it
	var seen bool
	for _, v := range a.ok(a.alice, "GET", "/api/v1/records?limit=50", nil)["records"].([]any) {
		if r := v.(map[string]any); r["title"] == "Swept the chimney" && r["done_by_name"] == "Bob" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("alice does not see bob's entry")
	}
	// Bob changes and removes what he logged, not Alice's
	a.ok(a.bob, "PUT", "/api/v1/records/"+id(logged), map[string]any{"title": "Swept the chimney (both)"})
	a.expect(400, a.bob, "PUT", "/api/v1/records/"+id(logged), map[string]any{"home_id": 999})
	a.expect(204, a.bob, "DELETE", "/api/v1/records/"+id(logged), nil)

	// Bob's export is his own: Alice's home is not in it
	if doc := a.ok(a.bob, "GET", "/api/v1/export.json", nil); doc["homes"] != nil && len(doc["homes"].([]any)) != 0 || doc["records"] != nil && len(doc["records"].([]any)) != 0 {
		t.Fatalf("bob's export carries alice's home: %v", doc["homes"])
	}

	// Bob's daily message lists the late upkeep in the shared home… once
	a.ok(a.alice, "POST", "/api/v1/jobs", map[string]any{"home_id": num(h, "id"), "title": "Clean the gutters", "due_on": store.AddDays(store.Today(), -2)})
	st, _ := a.st.GetSettings(context.Background(), a.ids["Bob"])
	st.NotifyUpkeep = true
	lines, late := a.s.sharedDueLines(context.Background(), a.ids["Bob"], st)
	if len(lines) != 1 || !late || !strings.Contains(lines[0], "Clean the gutters (House)") {
		t.Fatalf("bob's shared lines %v", lines)
	}
	if again, _ := a.s.sharedDueLines(context.Background(), a.ids["Bob"], st); len(again) != 0 {
		t.Fatalf("told twice: %v", again)
	}
	if c, _ := a.s.sharedDueLines(context.Background(), a.ids["Carol"], st); len(c) != 0 {
		t.Fatalf("carol is told about alice's home: %v", c)
	}

	// Bob leaves the space: the home is gone for him
	fs.mu.Lock()
	fs.us = []string{"alice@example.com"}
	fs.mu.Unlock()
	a.s.core.ForgetSpaces()
	if hs := homeIDs(a.list(a.bob, "/api/v1/homes")); len(hs) != 0 {
		t.Fatalf("bob still sees %v", hs)
	}
	a.expect(404, a.bob, "GET", home, nil)
	a.expect(404, a.bob, "POST", "/api/v1/jobs/"+alice["job"]+"/done", map[string]any{})
}

// The owner leaving a space shares with nobody there any more; the
// household reaches everyone.
func TestShareOwnerLeftAndHousehold(t *testing.T) {
	a, fs, carol := newShareApp(t)
	alice := a.seed(a.alice)
	home := "/api/v1/homes/" + alice["home"]
	a.ok(a.alice, "PUT", home, map[string]any{"share": "space:5"})
	fs.mu.Lock()
	fs.us = []string{"bob@example.com", "carol@example.com"}
	fs.mu.Unlock()
	a.s.core.ForgetSpaces()
	a.expect(404, a.bob, "GET", home, nil)
	// a value she can no longer pick stays as it is when she saves the home
	a.ok(a.alice, "PUT", home, map[string]any{"name": "House", "share": "space:5"})

	a.ok(a.alice, "PUT", home, map[string]any{"share": "household"})
	a.ok(a.bob, "GET", home, nil)
	a.ok(carol, "GET", home, nil)
	a.ok(a.alice, "PUT", home, map[string]any{"share": ""})
	a.expect(404, carol, "GET", home, nil)
}

func mustInt(s string) int64 {
	var n int64
	for _, c := range s {
		n = n*10 + int64(c-'0')
	}
	return n
}
