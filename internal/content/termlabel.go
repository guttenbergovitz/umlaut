package content

import (
	"context"
	"slices"
)

// termSeparator joins the names on the path to a term of a hierarchical taxonomy.
const termSeparator = " › "

// TermLabel names a record; a term of a hierarchical taxonomy is named by its path, so that two
// terms of one name can be told apart. An ancestor the reader may not see ends the path: a draft
// for the public, another user's record for an own scope. Hidden fields are left out of every name.
func (s *Service) TermLabel(ctx context.Context, typ string, rec Record, publicOnly bool, ownedBy string, hidden []string) string {
	coll, err := s.collection(typ)
	if err != nil {
		return rec.ID
	}
	label := labelled(coll, []Record{rec}, hidden)[0].Label
	if !coll.Hierarchical {
		return label
	}
	seen := []string{rec.ID}
	for {
		id, _ := rec.Data["parent"].(string)
		if id == "" || slices.Contains(seen, id) {
			return label
		}
		seen = append(seen, id)
		if rec, err = s.active(ctx, typ, id); err != nil || (ownedBy != "" && rec.CreatedBy != ownedBy) {
			return label
		}
		if publicOnly {
			if !rec.Published {
				return label
			}
			rec = rec.public()
		}
		label = labelled(coll, []Record{rec}, hidden)[0].Label + termSeparator + label
	}
}
