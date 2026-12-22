package content

import (
	"context"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"slices"
	"strings"
)

// MaxOptions bounds how many matches one options lookup returns. A picker that needs more narrows
// its text instead.
const MaxOptions = 50

// Option is one record offered by a picker: its ID, and the label it is shown with.
type Option struct {
	ID    string
	Label string
}

// OptionQuery selects the records of an options lookup.
type OptionQuery struct {
	// Text keeps records whose label contains it, ignoring case, or whose ID equals it. Empty keeps all.
	Text string
	// PublicOnly keeps published records only, as a public reader sees them.
	PublicOnly bool
	// OwnedBy keeps only records created by this user. Empty keeps every record.
	OwnedBy string
	// Filter keeps records that meet every equality condition, as a relation's filter does (ADR 0024).
	// Empty keeps every record. It reads the stored record, so it can use fields the viewer may not see.
	Filter map[string]any
	// Hidden names fields the viewer may not see. They are removed before the label is built and
	// matched, so a hidden value cannot leak through the label or the search.
	Hidden []string
}

// Options returns up to MaxOptions records of a collection for a picker, sorted by label then ID.
// Labels and matching use only fields the viewer may see.
func (s *Service) Options(ctx context.Context, typ string, q OptionQuery) ([]Option, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return nil, err
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return nil, err
	}
	hidden := map[string]bool{}
	for _, h := range q.Hidden {
		hidden[h] = true
	}
	needle := strings.ToLower(strings.TrimSpace(q.Text))
	var out []Option
	for _, rec := range recs {
		if q.PublicOnly && !rec.Published {
			continue
		}
		if q.PublicOnly {
			rec = rec.public()
		}
		if q.OwnedBy != "" && rec.CreatedBy != q.OwnedBy {
			continue
		}
		if !schema.MatchesFilter(rec.Data, q.Filter) {
			continue
		}
		visible := rec
		visible.Data = make(map[string]any, len(rec.Data))
		for k, v := range rec.Data {
			if !hidden[k] {
				visible.Data[k] = v
			}
		}
		label := RecordLabel(coll, visible)
		if needle != "" && !strings.Contains(strings.ToLower(label), needle) && rec.ID != q.Text {
			continue
		}
		out = append(out, Option{ID: rec.ID, Label: label})
	}
	slices.SortFunc(out, func(a, b Option) int {
		if c := strings.Compare(a.Label, b.Label); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(out) > MaxOptions {
		out = out[:MaxOptions]
	}
	return out, nil
}
