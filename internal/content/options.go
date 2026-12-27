package content

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// MaxOptions bounds how many choices one options lookup returns (ADR 0052).
const MaxOptions = 50

// Option is one record offered by a picker: its ID, and the label it is shown with.
type Option struct {
	ID    string
	Label string
	// Published and Mime let a media picker mark drafts and keep to pictures without another read.
	Published bool
	Mime      string
}

// TitleLimit is the most records the panel's title search reads of one type (ADR 0063).
const TitleLimit = 5000

// OptionQuery selects the choices of a picker. The choices come from an access pattern, as a list's do
// (ADR 0052), so a picker never reads the whole type.
type OptionQuery struct {
	// Pattern names the access pattern the choices come from. Required.
	Pattern string
	// Equal gives the filter fields of the pattern, as a list does.
	Equal map[string]string
	// ID, when set, keeps only the record with this ID. It is the only text lookup a picker has.
	ID string
	// PublicOnly keeps published records only, as a public reader sees them.
	PublicOnly bool
	// OwnedBy keeps only records created by this user. Empty keeps every record.
	OwnedBy string
	// Filter is the relation's own filter from the content model (ADR 0024). It is not a client value.
	Filter map[string]any
	// Hidden names fields the viewer may not see. They are removed before the label is built, so a
	// hidden value cannot leak through a label.
	Hidden []string
	// Limit caps the choices; 0 means MaxOptions. Only the panel's title search asks for more.
	Limit int
}

// Options returns up to MaxOptions choices of a collection, in the order of the pattern. Labels use
// only fields the viewer may see.
func (s *Service) Options(ctx context.Context, typ string, q OptionQuery) ([]Option, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return nil, err
	}
	// The plan is checked with the smallest legal page; the picker's own cap is applied below, because a
	// collection may set a page size below MaxOptions.
	plan, err := planList(coll, ListQuery{Pattern: q.Pattern, Equal: q.Equal, OwnedBy: q.OwnedBy, Limit: 1})
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit == 0 {
		limit = MaxOptions
	}
	var matched []Record
	if pr, ok := s.repo.(PatternRepository); ok {
		if equal, ok := merged(plan.filter, q.Filter); ok {
			m := plan.match(q.PublicOnly)
			m.Equal, m.ID, m.Limit = equal, q.ID, limit
			m.After = nil
			var rows []Record
			rows, err = pr.ListMatching(ctx, typ, m)
			if err != nil {
				return nil, err
			}
			for _, rec := range rows {
				if q.PublicOnly {
					rec = rec.public()
				}
				matched = append(matched, rec)
			}
			return s.options(ctx, typ, coll, matched, q), nil
		}
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		if !plan.keeps(rec, q.PublicOnly) || !schema.MatchesFilter(rec.Data, q.Filter) {
			continue
		}
		if q.ID != "" && rec.ID != q.ID {
			continue
		}
		if q.PublicOnly {
			rec = rec.public()
		}
		matched = append(matched, rec)
	}
	sort.SliceStable(matched, func(i, j int) bool { return plan.less(matched[i], matched[j]) })
	if len(matched) > limit {
		matched = matched[:limit]
	}
	return s.options(ctx, typ, coll, matched, q), nil
}

// options labels the choices; those of a hierarchical taxonomy carry their path and sort by it.
func (s *Service) options(ctx context.Context, typ string, coll schema.Collection, recs []Record, q OptionQuery) []Option {
	out := labelled(coll, recs, q.Hidden)
	if !coll.Hierarchical {
		return out
	}
	for i := range out {
		out[i].Label = s.TermLabel(ctx, typ, recs[i], q.PublicOnly, q.OwnedBy, q.Hidden)
	}
	slices.SortStableFunc(out, func(a, b Option) int { return strings.Compare(a.Label, b.Label) })
	return out
}

// labelled builds the choices of records already in picker order, with hidden fields left out of the label.
func labelled(coll schema.Collection, recs []Record, hiddenFields []string) []Option {
	hidden := slices.Clone(hiddenFields)
	out := make([]Option, 0, len(recs))
	for _, rec := range recs {
		visible := rec
		visible.Data = make(map[string]any, len(rec.Data))
		for k, v := range rec.Data {
			if !slices.Contains(hidden, k) {
				visible.Data[k] = v
			}
		}
		mime, _ := rec.Data["mime"].(string)
		out = append(out, Option{ID: rec.ID, Label: RecordLabel(coll, visible), Published: rec.Published, Mime: mime})
	}
	return out
}
