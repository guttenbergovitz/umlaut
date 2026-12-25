package content

import "context"

// Match is one pattern read that a repository may answer itself, from an index (ADR 0052). The rows
// come back kept by Equal, PublicOnly and OwnedBy, ordered by SortField in the direction Desc, strictly
// after After, and at most Limit of them.
type Match struct {
	Equal      map[string]any
	ID         string
	PublicOnly bool
	// SkipDeleted leaves out records in the trash.
	SkipDeleted bool
	OwnedBy     string
	SortField   string
	Desc        bool
	After       *Record
	Limit       int
}

// PatternRepository is a Repository that answers a Match itself. A repository that does not implement
// it is read whole, and the service matches the records (the memory repository does that).
type PatternRepository interface {
	ListMatching(ctx context.Context, typ string, m Match) ([]Record, error)
}

// OrderValue is the value a record is ordered by: its ID for "id", otherwise the stored field. A
// repository orders by the same value, so its pages and the service's agree.
func OrderValue(rec Record, field string) any {
	return sortKey(rec, field)
}

// merged returns the equality conditions of a plan with the extra ones of a relation filter. ok is false
// when the two name the same field: a repository cannot hold two conditions on one field.
func merged(plan, extra map[string]any) (map[string]any, bool) {
	out := make(map[string]any, len(plan)+len(extra))
	for k, v := range plan {
		out[k] = v
	}
	for k, v := range extra {
		if _, taken := out[k]; taken {
			return nil, false
		}
		out[k] = v
	}
	return out, true
}

// match turns a validated plan into the Match a repository answers. One extra row tells whether a
// next page exists.
func (p listPlan) match(publicOnly bool) Match {
	return Match{
		Equal:       p.filter,
		PublicOnly:  publicOnly,
		SkipDeleted: true,
		OwnedBy:     p.ownedBy,
		SortField:   p.sortField,
		Desc:        p.desc,
		After:       p.after,
		Limit:       p.limit + 1,
	}
}

// cut takes one page from rows that a repository returned for match. The rows already start after the
// cursor, so only the page size and the next cursor are left to set.
func (p listPlan) cut(rows []Record) Page {
	if len(rows) <= p.limit {
		return Page{Items: rows}
	}
	items := rows[:p.limit]
	last := items[len(items)-1]
	return Page{Items: items, NextCursor: encodeCursor(sortKey(last, p.sortField), last.ID)}
}
