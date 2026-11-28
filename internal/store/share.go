package store

import (
	"context"
	"strings"
	"sync"
)

// Sharing (Pocket Core docs/spaces.md): a home is private to its owner unless
// the owner shares it ("household" or "space:<n>"). Everything in a home —
// appliances, plants, upkeep, the log, meters — follows the home's share.
//
// Rows keep the owner's user_id. A request that may see shared homes carries
// their ids in its context (WithShared); the read queries then match
// "user_id = me OR home_id IN (homes shared with me)". Writes keep checking
// user_id, so they stay with the owner unless a handler acts for the owner on
// purpose (logging care in a shared home).

type sharedKey struct{}

type sharedSet struct {
	once sync.Once
	load func() []int64
	ids  []int64
}

// WithShared lets the reads in ctx also see the homes load returns (the homes
// other people shared with the person). load runs at most once, on first use.
func WithShared(ctx context.Context, load func() []int64) context.Context {
	return context.WithValue(ctx, sharedKey{}, &sharedSet{load: load})
}

// OwnOnly drops shared homes from ctx: only the person's own rows.
func OwnOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, sharedKey{}, (*sharedSet)(nil))
}

// SharedHomeIDs lists the homes shared with the person in ctx (nil = none).
func SharedHomeIDs(ctx context.Context) []int64 {
	set, _ := ctx.Value(sharedKey{}).(*sharedSet)
	if set == nil {
		return nil
	}
	set.once.Do(func() {
		if set.load != nil {
			set.ids = set.load()
		}
	})
	return set.ids
}

// vis is the "mine or shared with me" condition for a row: userCol is the
// owner column, homeCol the home it belongs to ("h.id" for homes).
func vis(ctx context.Context, userCol, homeCol string, uid int64) (string, []any) {
	ids := SharedHomeIDs(ctx)
	if len(ids) == 0 {
		return userCol + ` = ?`, []any{uid}
	}
	args := []any{uid}
	for _, id := range ids {
		args = append(args, id)
	}
	return `(` + userCol + ` = ? OR ` + homeCol + ` IN (?` + strings.Repeat(`, ?`, len(ids)-1) + `))`, args
}

// SharedHome is a home someone else shared, as the sharing check needs it.
type SharedHome struct {
	ID         int64
	OwnerID    int64
	OwnerEmail string
	Share      string
}

// HomesSharedIn lists other people's homes shared as one of shares.
func (s *Store) HomesSharedIn(ctx context.Context, uid int64, shares []string) ([]SharedHome, error) {
	if len(shares) == 0 {
		return nil, nil
	}
	args := []any{uid}
	for _, sh := range shares {
		args = append(args, sh)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT h.id, h.user_id, u.email, h.share FROM homes h JOIN users u ON u.id = h.user_id
		WHERE h.user_id <> ? AND h.share IN (?`+strings.Repeat(`, ?`, len(shares)-1)+`) ORDER BY h.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SharedHome
	for rows.Next() {
		var h SharedHome
		if err := rows.Scan(&h.ID, &h.OwnerID, &h.OwnerEmail, &h.Share); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
