package content

import (
	"context"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// MergePatch applies a JSON Merge Patch (RFC 7396) to the current draft data under the write lock.
// Omitted keys are kept, null removes a key, objects merge recursively and other values (arrays
// included) replace the stored value. Revision pinning via ExpectRevision, validation, generated
// slugs and claims storage run inside the same critical section.
func (s *Service) MergePatch(ctx context.Context, typ, id string, patch map[string]any) (Record, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	data := mergeValues(rec.Data, patch)
	if typ == schema.MediaType {
		if data, err = s.keepMediaFiles(ctx, id, data); err != nil {
			return Record{}, err
		}
	}
	data, verr := s.withGeneratedSlugs(ctx, typ, id, coll, data)
	if verr != nil {
		return Record{}, verr
	}
	if verr := s.validate(ctx, typ, id, coll, data); verr != nil {
		return Record{}, verr
	}
	if coll.Hierarchical {
		if err = s.checkParentChain(ctx, typ, id, data["parent"]); err != nil {
			return Record{}, err
		}
	}
	return s.storeData(ctx, typ, coll, rec, data)
}

// mergeValues applies RFC 7396 rules onto a deep copy of base so neither input is aliased by the result.
func mergeValues(base, patch map[string]any) map[string]any {
	out, _ := deepCopyJSON(base).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range patch {
		if v == nil {
			delete(out, k)
			continue
		}
		if pm, ok := v.(map[string]any); ok {
			if bm, ok := out[k].(map[string]any); ok {
				out[k] = mergeValues(bm, pm)
			} else {
				out[k] = mergeValues(nil, pm)
			}
			continue
		}
		out[k] = deepCopyJSON(v)
	}
	return out
}

func deepCopyJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = deepCopyJSON(e)
		}
		return m
	case []any:
		s := make([]any, len(x))
		for i, e := range x {
			s[i] = deepCopyJSON(e)
		}
		return s
	default:
		return v
	}
}
