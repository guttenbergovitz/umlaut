package content

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// liveClaim starts the claim of the published lookup slug, so that a public lookup finds its record
// with one keyed read, and finds the old slug until the record is published again (ADR 0038).
const liveClaim = "live:"

// claimsOf returns the slug values a record holds: by field in its draft, and its published lookup
// slug. An empty slug claims nothing, and neither does a record in the trash.
func claimsOf(coll schema.Collection, rec Record) map[string]string {
	claims := map[string]string{}
	if rec.DeletedAt != nil {
		return claims
	}
	field := coll.LookupSlug()
	if v, _ := rec.Live[field].(string); rec.Published && v != "" {
		claims[liveClaim+field] = v
	}
	for name, f := range coll.Fields {
		if f.Type != schema.Slug {
			continue
		}
		if v, _ := rec.Data[name].(string); v != "" {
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
			Field:   strings.TrimPrefix(claimed.Field, liveClaim),
			Message: "is already used by another " + typ + " record",
		}}}
	}
	return err
}

// liveClaimRefused reports whether another record holds the published slug, which only records written
// before published slugs were claimed can share.
func liveClaimRefused(err error) bool {
	var claimed *SlugClaimedError
	return errors.As(err, &claimed) && strings.HasPrefix(claimed.Field, liveClaim)
}

// BySlug returns the published version of the record whose published lookup slug is slug. A draft is
// never found, and a slug changed in a draft is found under the old value until it is published.
func (s *Service) BySlug(ctx context.Context, typ, slug string) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	field := coll.LookupSlug()
	if field == "" || slug == "" {
		return Record{}, ErrNotFound
	}
	id, err := s.repo.SlugOwner(ctx, typ, liveClaim+field, slug)
	if err != nil {
		return Record{}, err
	}
	rec, err := s.Get(ctx, typ, id, true)
	if err == nil && rec.Data[field] != slug {
		return Record{}, ErrNotFound
	}
	return rec, err
}

// storeData gives rec the data and its matching claims in one repository write. A refused claim
// or a failed write leaves both the stored record and its previous claims unchanged.
func (s *Service) storeData(ctx context.Context, typ string, coll schema.Collection, rec Record, data map[string]any) (Record, error) {
	rec.Data = data
	rec.Claims = claimsOf(coll, rec)
	err := s.repo.Update(ctx, rec)
	if liveClaimRefused(err) {
		// What is already public does not stop work on the draft; publishing it is refused.
		delete(rec.Claims, liveClaim+coll.LookupSlug())
		err = s.repo.Update(ctx, rec)
	}
	if err != nil {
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
			claims := claimsOf(coll, rec)
			err := s.repo.SetSlugClaims(ctx, typ, rec.ID, claims)
			if liveClaimRefused(err) {
				field := coll.LookupSlug()
				conflicts = append(conflicts, fmt.Sprintf("%s %s: published %s is already claimed", typ, rec.ID, field))
				delete(claims, liveClaim+field)
				err = s.repo.SetSlugClaims(ctx, typ, rec.ID, claims)
			}
			var claimed *SlugClaimedError
			if errors.As(err, &claimed) {
				conflicts = append(conflicts, fmt.Sprintf("%s %s: %s is already claimed", typ, rec.ID, claimed.Field))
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
