package content

import (
	"context"
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// Counts is how many records of a type a caller may see, by status. It uses the same rule as
// ListPage, so a count and a list for the same caller always agree.
type Counts struct {
	Total     int
	Published int
	Draft     int
	// Recent are the latest changed of the counted records, newest first, at most recentLimit
	// (ADR 0064). Counting reads them anyway.
	Recent []Record
	// Waiting are the counted records whose draft waits for a review (ADR 0067).
	Waiting []Record
}

const recentLimit = 10

// Count counts the records of a collection that ListPage would return for the same publicOnly and
// ownedBy, with no filter or paging.
func (s *Service) Count(ctx context.Context, typ string, publicOnly bool, ownedBy string) (Counts, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Counts{}, err
	}
	plan, err := planList(coll, ListQuery{Pattern: schema.ImplicitPattern, OwnedBy: ownedBy})
	if err != nil {
		return Counts{}, err
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return Counts{}, err
	}
	var c Counts
	for _, rec := range recs {
		if !plan.keeps(rec, publicOnly) {
			continue
		}
		c.Total++
		if rec.UpdatedAt != nil {
			c.Recent = append(c.Recent, rec)
		}
		if rec.ReviewState() == ReviewRequested && s.NeedsApproval(typ) {
			c.Waiting = append(c.Waiting, rec)
		}
		if rec.Published {
			c.Published++
		}
	}
	c.Draft = c.Total - c.Published
	slices.SortStableFunc(c.Recent, func(a, b Record) int { return b.UpdatedAt.Compare(*a.UpdatedAt) })
	c.Recent = c.Recent[:min(len(c.Recent), recentLimit)]
	return c, nil
}
