package server

import (
	"net/http"
	"strconv"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-home/internal/store"
)

// Listed fields only (docs/records.md in pocket-homelab-core): a reader that
// analyses, such as Pocket Insights, reads the person's homes, things, upkeep
// and the log of work done through GET /api/v1/pocket/records under its own
// scope pocket:records, cut down to the fields below. Never addresses, notes,
// serial numbers, manual links, attachments or photos, nor a pro's phone,
// e-mail or website.

// records is the route's contract (scope, offer); the lists come from
// (*Server).records, bound to the store.
var records = &core.Records{Schema: "1"}

var recordsKinds = []struct {
	kind   string
	fields []string
}{
	{"home", []string{"id", "name", "kind", "year_built", "area_m2", "currency", "archived", "created_at"}},
	{"thing", []string{"id", "home_id", "home_name", "name", "category", "room", "brand", "model", "installed_on", "purchased_on", "price", "currency",
		"vendor", "warranty_until", "inventory_id", "archived", "created_at"}},
	{"pro", []string{"id", "name", "trade", "company", "rating", "contact_id", "created_at"}},
	{"job", []string{"id", "home_id", "home_name", "thing_id", "thing_name", "room", "category", "plant_id", "care", "pro_id", "pro_name", "title",
		"every_n", "every_unit", "due_on", "est_cost", "currency", "last_done", "done_count", "paused", "finished_at", "status", "task_id", "created_at"}},
	{"record", []string{"id", "home_id", "home_name", "thing_id", "thing_name", "room", "category", "plant_id", "job_id", "job_title", "pro_id",
		"pro_name", "date", "kind", "title", "cost", "currency", "money_tx_id", "created_at"}},
}

// where is a thing's room and category, for upkeep and the log.
type where struct {
	Room     string `json:"room"`
	Category string `json:"category"`
}

func (s *Server) records() *core.Records {
	byID := func(n int, id func(i int) int64, v func(i int) any) map[string]any {
		out := make(map[string]any, n)
		for i := 0; i < n; i++ {
			out[strconv.FormatInt(id(i), 10)] = v(i)
		}
		return out
	}
	places := func(r *http.Request) (map[int64]where, error) {
		things, err := s.store.ListThings(r.Context(), actorID(r.Context()), store.ThingFilter{Archived: true})
		out := map[int64]where{}
		for _, t := range things {
			out[t.ID] = where{t.Room, t.Category}
		}
		return out, err
	}
	at := func(m map[int64]where, id *int64) where {
		if id == nil {
			return where{}
		}
		return m[*id]
	}
	lists := map[string]func(r *http.Request) (map[string]any, error){
		"home": func(r *http.Request) (map[string]any, error) {
			l, err := s.store.ListHomes(r.Context(), actorID(r.Context()))
			return byID(len(l), func(i int) int64 { return l[i].ID }, func(i int) any { return l[i] }), err
		},
		"thing": func(r *http.Request) (map[string]any, error) {
			l, err := s.store.ListThings(r.Context(), actorID(r.Context()), store.ThingFilter{Archived: true})
			return byID(len(l), func(i int) int64 { return l[i].ID }, func(i int) any { return l[i] }), err
		},
		"pro": func(r *http.Request) (map[string]any, error) {
			l, err := s.store.ListPros(r.Context(), actorID(r.Context()), "")
			return byID(len(l), func(i int) int64 { return l[i].ID }, func(i int) any { return l[i] }), err
		},
		"job": func(r *http.Request) (map[string]any, error) {
			m, err := places(r)
			if err != nil {
				return nil, err
			}
			l, err := s.store.ListJobs(r.Context(), actorID(r.Context()), store.JobFilter{All: true})
			return byID(len(l), func(i int) int64 { return l[i].ID }, func(i int) any {
				return struct {
					store.Job
					where
				}{l[i], at(m, l[i].ThingID)}
			}), err
		},
		"record": func(r *http.Request) (map[string]any, error) {
			m, err := places(r)
			if err != nil {
				return nil, err
			}
			l, _, err := s.store.ListRecords(r.Context(), actorID(r.Context()), store.RecordFilter{})
			return byID(len(l), func(i int) int64 { return l[i].ID }, func(i int) any {
				return struct {
					store.Record
					where
				}{l[i], at(m, l[i].ThingID)}
			}), err
		},
	}
	rs := &core.Records{Schema: records.Schema,
		Meta: func(r *http.Request) (map[string]any, error) {
			return map[string]any{"app": "pocket-home", "version": Version, "exported_at": store.Now(),
				"money": "minor units (cents) of each record's currency"}, nil
		}}
	for _, k := range recordsKinds {
		rs.Kinds = append(rs.Kinds, core.RecordKind{Kind: k.kind, Fields: k.fields, List: lists[k.kind]})
	}
	return rs
}
