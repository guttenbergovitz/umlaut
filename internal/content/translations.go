package content

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// ErrNotTranslatable means the type has no translation of its own for the locale: the locale is the
// default or unsupported, or the type is not translated field by field (ADR 0056).
var ErrNotTranslatable = errors.New("content: no translation for this type and locale")

// Translatable returns ErrNotTranslatable unless records of typ hold a translation for locale.
func (s *Service) Translatable(typ, locale string) error {
	if _, err := s.collection(typ); err != nil {
		return err
	}
	if !slices.Contains(s.TranslationLocales(typ), locale) {
		return ErrNotTranslatable
	}
	return nil
}

// TranslationLocales names the locales records of typ are translated into, in configuration order.
func (s *Service) TranslationLocales(typ string) []string {
	coll, ok := s.model.Collections[typ]
	if !ok || coll.Localisation.Effective().Mode != schema.LocaleModeFields {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.model.Locales.Supported), func(l string) bool { return l == s.model.Locales.Default })
}

// SetTranslation replaces the draft translation of a record for one locale. overlay holds localised
// fields only; an empty overlay removes the translation. The public copy changes on the next publish.
func (s *Service) SetTranslation(ctx context.Context, typ, id, locale string, overlay map[string]any) (Record, error) {
	if err := s.Translatable(typ, locale); err != nil {
		return Record{}, err
	}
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
	rec, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	var problems []schema.FieldError
	for _, name := range slices.Sorted(maps.Keys(overlay)) {
		switch f, ok := coll.Fields[name]; {
		case !ok || !f.Localized:
			problems = append(problems, schema.FieldError{Field: name, Message: "is not a localised field"})
		case f.Type == schema.Slug:
			// ponytail: slug claims have no locale scope yet (ADR 0039, umlaut-3ip).
			problems = append(problems, schema.FieldError{Field: name, Message: "cannot be translated yet: slugs are unique in the default locale only"})
		}
	}
	if len(problems) > 0 {
		return Record{}, &ValidationError{Errors: problems}
	}
	// The translation must be valid in place of the base values it covers.
	merged := cloneData(rec.Data)
	maps.Copy(merged, overlay)
	if err := s.validate(ctx, typ, id, coll, merged); err != nil {
		return Record{}, err
	}
	rec.Translations = cloneTranslations(rec.Translations)
	if len(overlay) == 0 {
		delete(rec.Translations, locale)
	} else {
		if rec.Translations == nil {
			rec.Translations = map[string]map[string]any{}
		}
		rec.Translations[locale] = cloneData(overlay)
	}
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}
