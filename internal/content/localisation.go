package content

import (
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// ResolveLocale resolves rec's data for locale according to the collection's localisation policy
// (ADR 0032, ADR 0033). It returns the resolved record copy, the locale actually served (which may
// differ when fallback applies), and false when no value is available under the fallback policy.
func ResolveLocale(model *schema.Model, typ string, rec Record, locale string, public bool) (Record, string, bool) {
	coll, ok := model.Collections[typ]
	if !ok {
		return Record{}, "", false
	}
	policy := coll.Localisation.Effective()
	def := model.Locales.Default
	if policy.Mode == schema.LocaleModeShared || locale == "" || (def != "" && locale == def) {
		return cloneRecord(rec), def, true
	}

	chain := model.Locales.FallbackChain(policy, locale, public)
	out := cloneRecord(rec)

	if policy.Mode == schema.LocaleModeDocument {
		for _, cand := range chain {
			if cand == def {
				return out, def, true
			}
			if edition, exists := rec.Translations[cand]; exists {
				out.Data = cloneData(edition)
				return out, cand, true
			}
		}
		return Record{}, "", false
	}

	// fields mode: merge localized fields from the first matching candidate onto base.
	merged := cloneData(out.Data)
	for _, cand := range chain {
		if cand == def {
			return out, def, true
		}
		overlay, exists := rec.Translations[cand]
		if !exists {
			continue
		}
		clonedOverlay := cloneData(overlay)
		applied := false
		for fname, f := range coll.Fields {
			if !f.Localized {
				continue
			}
			if val, ok := clonedOverlay[fname]; ok {
				merged[fname] = val
				applied = true
			}
		}
		if applied {
			out.Data = merged
			return out, cand, true
		}
	}
	return Record{}, "", false
}
