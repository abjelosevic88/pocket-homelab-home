package server

import (
	"context"
	"net/http"
	"strings"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-home/internal/store"
)

// Sharing a home (Pocket Core docs/spaces.md). The owner picks who else sees
// a home: only them (""), everyone on the box ("household") or a space made
// in Core ("space:<n>"). Everything in the home follows: its appliances,
// plants, upkeep, the log and the meters.
//
// People the home is shared with may see all of it and look after it: mark
// upkeep and plant care done, add to the log (and change or remove what they
// logged themselves) and read the meters. Changing the home or anything in
// it, deleting it and changing who it is shared with stay with the owner;
// costs they log are not booked in anyone's Pocket Money. Their reminders
// list due and late upkeep and plant care in shared homes too; warranties,
// meter-reading days and the Core events stay the owner's.

// withShared lets the item routes see homes shared with the person; the
// spaces are asked of Core once per request, only when a read needs them.
func (s *Server) withShared(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r.Context())
		if u == nil || !s.core.Configured() {
			next.ServeHTTP(w, r)
			return
		}
		base := r.Context()
		ctx := store.WithShared(base, func() []int64 { return s.sharedHomeIDs(base, u) })
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ownOnly keeps a route to the person's own homes (changing things).
func ownOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h(w, r.WithContext(store.OwnOnly(r.Context())))
	}
}

// sharedHomeIDs lists the homes other people shared with u: shared as a
// space u is in, and (for a space) the owner still in it too.
func (s *Server) sharedHomeIDs(ctx context.Context, u *store.User) []int64 {
	spaces, err := s.core.Spaces(ctx, u.Email)
	if err != nil || len(spaces) == 0 {
		return nil
	}
	members := map[string]map[string]bool{}
	var ids []string
	for _, sp := range spaces {
		ids = append(ids, sp.ID)
		m := map[string]bool{}
		for _, x := range sp.Members {
			m[strings.ToLower(x.Email)] = true
		}
		members[sp.ID] = m
	}
	homes, err := s.store.HomesSharedIn(ctx, u.ID, ids)
	if err != nil {
		return nil
	}
	var out []int64
	for _, h := range homes {
		if h.Share != core.ShareHousehold && !members[h.Share][strings.ToLower(h.OwnerEmail)] {
			continue // the owner left the space: it reaches nobody there
		}
		out = append(out, h.ID)
	}
	return out
}

// shareAllowed checks a share value the owner picked: "" always, otherwise
// one of their spaces (or the value the home already has, e.g. a space they
// left, kept as it is).
func (s *Server) shareAllowed(ctx context.Context, email, share, current string) string {
	switch {
	case share == current || share == core.SharePrivate:
		return ""
	case !core.ValidShare(share):
		return "share is \"\", \"household\" or \"space:<n>\""
	case !s.core.Configured():
		return "sharing needs Pocket Core"
	}
	spaces, err := s.core.Spaces(ctx, email)
	if err != nil {
		return "Pocket Core did not answer; try again"
	}
	for _, sp := range spaces {
		if sp.ID == share {
			return ""
		}
	}
	return "you are not in that space"
}

// notYours answers a change to a home someone else shared.
func notYours(w http.ResponseWriter, owner string) {
	writeErr(w, http.StatusForbidden, "only "+firstNonEmpty(owner, "the owner")+" can change this")
}

// sharedDueLines is the part of a person's daily message about homes others
// shared with them: upkeep and plant care that became due today or is late,
// each told once per due date. The owner's own message, events and
// "already told" marks are left alone.
func (s *Server) sharedDueLines(ctx context.Context, uid int64, st store.Settings) (lines []string, late bool) {
	if !s.core.Configured() || (!st.NotifyUpkeep && !st.NotifyPlants) {
		return nil, false
	}
	u, err := s.store.GetUser(ctx, uid)
	if err != nil {
		return nil, false
	}
	ids := s.sharedHomeIDs(ctx, u)
	if len(ids) == 0 {
		return nil, false
	}
	sctx := store.WithShared(ctx, func() []int64 { return ids })
	var plants plantDue
	for _, hid := range ids {
		jobs, _ := s.store.ListJobs(sctx, uid, store.JobFilter{HomeID: hid})
		for _, j := range jobs {
			if j.UserID == uid || j.Paused || (j.Status != store.StatusDue && j.Status != store.StatusOverdue) {
				continue
			}
			key := "shared-push:" + itoa(uid) + ":" + itoa(j.ID) + ":" + j.Status + ":" + j.DueOn
			if _, _, told := s.store.CacheGet(ctx, key); told {
				continue
			}
			if j.PlantID != nil {
				if st.NotifyPlants {
					_ = s.store.CachePut(ctx, key, "1")
					plants.add(j)
				}
				continue
			}
			if !st.NotifyUpkeep {
				continue
			}
			_ = s.store.CachePut(ctx, key, "1")
			name := jobName(j) + " (" + j.HomeName + ")"
			if j.Status == store.StatusOverdue {
				lines = append(lines, "• "+name+" — overdue by "+itoa(int64(-j.DaysLeft))+" "+dayWord(-j.DaysLeft))
				late = true
			} else {
				lines = append(lines, "• "+name+" — due today")
			}
		}
	}
	return append(lines, plants.lines()...), late
}
