package server

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/abjelosevic88/pocket-homelab-home/internal/store"
)

// handleOverview is the first page: what needs doing, what is coming,
// what was done lately, what it cost, warranties and meters.
func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	home := int64(queryInt(r, "home_id"))
	today := store.Today()
	homes, err := s.store.ListHomes(ctx, uid)
	if err != nil {
		s.fail(w, err, "overview")
		return
	}
	if homes == nil {
		homes = []store.Home{}
	}
	jobs, _ := s.store.ListJobs(ctx, uid, store.JobFilter{HomeID: home, Until: store.AddDays(today, 60)})
	attention, upcoming := []store.Job{}, []store.Job{}
	counts := map[string]int{"overdue": 0, "due": 0, "soon": 0}
	for _, j := range jobs {
		switch j.Status {
		case store.StatusOverdue, store.StatusDue, store.StatusSoon:
			attention = append(attention, j)
			counts[j.Status]++
		default:
			// watering and feeding every few weeks would crowd out the
			// house: only rare plant care (repotting) is "coming up"
			if j.PlantID != nil && intervalDays(j) <= 92 {
				continue
			}
			upcoming = append(upcoming, j)
		}
	}
	if len(upcoming) > 8 {
		upcoming = upcoming[:8]
	}
	recent, _, _ := s.store.ListRecords(ctx, uid, store.RecordFilter{HomeID: home, Scope: "house", Limit: 6})
	plants, _ := s.store.ListPlants(ctx, uid, store.PlantFilter{HomeID: home})
	plantView := map[string]int{"count": len(plants), "needs_care": 0, "water_due": 0}
	for _, p := range plants {
		if p.Status == store.StatusOverdue || p.Status == store.StatusDue {
			plantView["needs_care"]++
		}
		for _, c := range p.Care {
			if c.Care == "water" && (c.Status == store.StatusOverdue || c.Status == store.StatusDue) {
				plantView["water_due"]++
			}
		}
	}
	things, _ := s.store.ListThings(ctx, uid, store.ThingFilter{HomeID: home})
	warranties := []map[string]any{}
	for _, t := range things {
		if st := warrantyState(t.WarrantyUntil, today); st == "ending" || (st == "ended" && store.DaysBetween(t.WarrantyUntil, today) <= 30) {
			warranties = append(warranties, map[string]any{"thing_id": t.ID, "name": t.Name, "until": t.WarrantyUntil, "state": st, "days": store.DaysBetween(today, t.WarrantyUntil)})
		}
	}
	sort.Slice(warranties, func(i, j int) bool { return warranties[i]["until"].(string) < warranties[j]["until"].(string) })
	meters, _ := s.store.ListMeters(ctx, uid, home)
	meterViews := []map[string]any{}
	for _, m := range meters {
		if m.Archived {
			continue
		}
		v := map[string]any{"id": m.ID, "name": m.Name, "kind": m.Kind, "unit": m.Unit, "home_name": m.HomeName, "last": m.Last, "readings": m.Readings}
		v["needs_reading"] = m.Last == nil || store.DaysBetween(m.Last.ReadOn, today) > 35
		meterViews = append(meterViews, v)
	}
	yearFrom := today[:4] + "-01-01"
	spentYear, _ := s.store.Spending(ctx, uid, home, "year", yearFrom, today)
	lastYear, _ := s.store.Spending(ctx, uid, home, "year", store.AddDays(yearFrom, -365)[:4]+"-01-01", store.AddDays(today, -365))
	writeJSON(w, http.StatusOK, map[string]any{"today": today, "homes": homes, "counts": counts, "attention": attention, "upcoming": upcoming, "recent": recent,
		"warranties": warranties, "meters": meterViews, "things": len(things), "plants": plantView, "spent_year": spentYear, "spent_last_year_to_date": lastYear})
}

// handleDay is one day in the home: what was done and read — what Pocket
// Day writes into the journal.
func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	date := chi.URLParam(r, "date")
	if !validDate(date) || date == "" {
		writeErr(w, http.StatusBadRequest, "the date is YYYY-MM-DD")
		return
	}
	d, err := s.dayOf(ctx, uid, date)
	if err != nil {
		s.fail(w, err, "day")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": date, "records": d.recs, "readings": d.readings, "due": d.due, "plant_care": d.care})
}

// homeDay is what /day and Pocket Day's capability read for one day.
type homeDay struct {
	recs     []store.Record
	readings []map[string]any
	due      []store.Job
	care     []map[string]any
}

// dayOf gathers one day: the log, the meters read, the upkeep due that day
// and still open, and the plant care by kind.
func (s *Server) dayOf(ctx context.Context, uid int64, date string) (*homeDay, error) {
	recs, _, err := s.store.ListRecords(ctx, uid, store.RecordFilter{From: date, To: date})
	if err != nil {
		return nil, err
	}
	readings := []map[string]any{}
	meters, _ := s.store.ListMeters(ctx, uid, 0)
	for _, m := range meters {
		rs, _ := s.store.ListReadings(ctx, m.UserID, m.ID, 0)
		for _, rd := range rs {
			if rd.ReadOn == date {
				readings = append(readings, map[string]any{"meter_id": m.ID, "meter": m.Name, "kind": m.Kind, "unit": m.Unit, "value": rd.Value, "usage": rd.Usage, "days": rd.Days})
			}
		}
	}
	due, _ := s.store.ListJobs(ctx, uid, store.JobFilter{Until: date})
	dueThat := []store.Job{}
	for _, j := range due {
		if j.DueOn == date {
			dueThat = append(dueThat, j)
		}
	}
	// plant care that day, by kind: "Watered: Monstera, Pothos"
	care := []map[string]any{}
	at := map[string]int{}
	for _, rc := range recs {
		if rc.PlantID == nil || rc.Kind != "plant" {
			continue
		}
		c := ""
		if rc.JobID != nil {
			if j, err := s.store.GetJob(ctx, uid, *rc.JobID); err == nil {
				c = j.Care
			}
		}
		i, ok := at[c]
		if !ok {
			i = len(care)
			at[c] = i
			label := "Looked after"
			if n, ok := careNames[c]; ok {
				label = n[1]
			}
			care = append(care, map[string]any{"care": c, "label": label, "plants": []string{}, "plant_ids": []int64{}})
		}
		care[i]["plants"] = append(care[i]["plants"].([]string), rc.PlantName)
		care[i]["plant_ids"] = append(care[i]["plant_ids"].([]int64), *rc.PlantID)
	}
	return &homeDay{recs: recs, readings: readings, due: dueThat, care: care}, nil
}

// intervalDays is about how many days a job comes round in (0 = once).
func intervalDays(j store.Job) int {
	return map[string]int{"day": 1, "week": 7, "month": 30, "year": 365}[j.EveryUnit] * j.EveryN
}

// handleSearch looks through homes, things, plants, upkeep, the log, pros and meters.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 200 {
		writeErr(w, http.StatusBadRequest, "search for 1 to 200 characters")
		return
	}
	limit := queryInt(r, "limit")
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	f := s.find(ctx, uid, q, limit)
	writeJSON(w, http.StatusOK, map[string]any{"query": q, "homes": f.homes, "things": f.things, "plants": f.plants, "jobs": f.jobs, "records": f.recs, "pros": f.pros, "meters": f.meters})
}

// homeFinds is what /search and Pocket Search's capability find.
type homeFinds struct {
	homes  []store.Home
	things []store.Thing
	plants []store.Plant
	jobs   []store.Job
	recs   []store.Record
	pros   []store.Pro
	meters []store.Meter
}

// find looks through the person's homes, things, plants, upkeep, the log,
// pros and meters, at most limit of each.
func (s *Server) find(ctx context.Context, uid int64, q string, limit int) homeFinds {
	lq := strings.ToLower(q)
	homes := []store.Home{}
	hs, _ := s.store.ListHomes(ctx, uid)
	for _, h := range hs {
		if strings.Contains(strings.ToLower(h.Name+" "+h.Address+" "+h.Notes), lq) {
			homes = append(homes, h)
		}
	}
	things, _ := s.store.ListThings(ctx, uid, store.ThingFilter{Q: q, Archived: true})
	plants, _ := s.store.ListPlants(ctx, uid, store.PlantFilter{Q: q, Archived: true})
	jobs, _ := s.store.ListJobs(ctx, uid, store.JobFilter{Q: q})
	recs, _, _ := s.store.ListRecords(ctx, uid, store.RecordFilter{Q: q, Limit: limit})
	pros, _ := s.store.ListPros(ctx, uid, q)
	meters := []store.Meter{}
	ms, _ := s.store.ListMeters(ctx, uid, 0)
	for _, m := range ms {
		if strings.Contains(strings.ToLower(m.Name+" "+m.Number+" "+m.Notes+" "+m.Kind), lq) {
			meters = append(meters, m)
		}
	}
	cut := func(n int) int {
		if n > limit {
			return limit
		}
		return n
	}
	if things == nil {
		things = []store.Thing{}
	}
	if pros == nil {
		pros = []store.Pro{}
	}
	return homeFinds{homes: homes[:cut(len(homes))], things: things[:cut(len(things))], plants: plants[:cut(len(plants))], jobs: jobs[:cut(len(jobs))],
		recs: recs, pros: pros[:cut(len(pros))], meters: meters[:cut(len(meters))]}
}
