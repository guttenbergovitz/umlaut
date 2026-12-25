package content

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// claimsOf returns the slug values a record's data holds, by field. An empty slug claims nothing.
func claimsOf(coll schema.Collection, data map[string]any) map[string]string {
	claims := map[string]string{}
	for name, f := range coll.Fields {
		if f.Type != schema.Slug {
			continue
		}
		if v, _ := data[name].(string); v != "" {
			claims[name] = v
		}
	}
	return claims
}

// claimError reports a refused claim as the same validation error the application check gives. Other errors
// pass through.
func claimError(typ string, err error) error {
	var claimed *SlugClaimedError
	if errors.As(err, &claimed) {
		return &ValidationError{Errors: []schema.FieldError{{
			Field:   claimed.Field,
			Message: "is already used by another " + typ + " record",
		}}}
	}
	return err
}

// claimSlugs moves the claims of record id to data, in its own write. A value another record holds is refused
// and then no claim changes.
func (s *Service) claimSlugs(ctx context.Context, typ, id string, coll schema.Collection, data map[string]any) error {
	return claimError(typ, s.repo.SetSlugClaims(ctx, typ, id, claimsOf(coll, data)))
}

// storeData gives rec the data and moves its claims to match. The claims move first, so a
// refused claim leaves the stored record unchanged. If the write then fails, the old claims
// are put back on a best-effort basis; the record itself is unchanged either way.
func (s *Service) storeData(ctx context.Context, typ string, coll schema.Collection, rec Record, data map[string]any) (Record, error) {
	rec.Data = data
	rec.Claims = claimsOf(coll, data)
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, claimError(typ, err)
	}
	rec.Claims = nil
	return rec, nil
}

// ClaimExisting gives every stored record its slug claims. It runs at start-up, for records
// written before claims were stored, or left in conflict by an earlier race. It returns one
// line per refused record, sorted. A refused record holds no claim until an editor changes its
// slugs, so a value it still shows stays available to others.
func (s *Service) ClaimExisting(ctx context.Context) ([]string, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer unlock()
	var conflicts []string
	for typ, coll := range s.model.Collections {
		recs, err := s.repo.List(ctx, typ)
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			err := s.claimSlugs(ctx, typ, rec.ID, coll, rec.Data)
			var verr *ValidationError
			if errors.As(err, &verr) {
				conflicts = append(conflicts, fmt.Sprintf("%s %s: %s is already claimed", typ, rec.ID, verr.Errors[0].Field))
				continue
			}
			if err != nil {
				return nil, err
			}
		}
	}
	sort.Strings(conflicts)
	return conflicts, nil
}
