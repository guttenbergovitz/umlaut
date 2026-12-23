package schema

import (
	"fmt"
	"maps"
	"slices"
)

// Localisation modes per content type (ADR 0033).
const (
	LocaleModeShared   = "shared"
	LocaleModeFields   = "fields"
	LocaleModeDocument = "document"
)

// Fallback modes for editorial and public reads (ADR 0033).
const (
	FallbackNone    = "none"
	FallbackDefault = "default"
	FallbackChain   = "chain"
)

// Locales declares the instance languages and fallback chains (ADR 0032, ADR 0033).
type Locales struct {
	Default   string              `yaml:"default"`
	Supported []string            `yaml:"supported"`
	Fallbacks map[string][]string `yaml:"fallbacks"`
}

// LocalisationPolicy sets how one content type handles translations and fallbacks (ADR 0033).
type LocalisationPolicy struct {
	Mode           string `yaml:"mode"`
	Fallback       string `yaml:"fallback"`
	PublicFallback string `yaml:"public_fallback"`
}

// Effective returns policy with ADR 0033 defaults applied:
// mode "shared", editorial fallback "chain", public fallback "none".
func (p LocalisationPolicy) Effective() LocalisationPolicy {
	if p.Mode == "" {
		p.Mode = LocaleModeShared
	}
	if p.Fallback == "" {
		p.Fallback = FallbackChain
	}
	if p.PublicFallback == "" {
		p.PublicFallback = FallbackNone
	}
	return p
}

// FallbackChain returns the ordered list of locales to try when reading locale.
// For editorial reads public is false (uses Fallback); for public delivery public is true
// (uses PublicFallback).
func (l Locales) FallbackChain(policy LocalisationPolicy, locale string, public bool) []string {
	if locale == "" || (l.Default != "" && locale == l.Default) {
		if l.Default != "" {
			return []string{l.Default}
		}
		return []string{locale}
	}
	eff := policy.Effective()
	fb := eff.Fallback
	if public {
		fb = eff.PublicFallback
	}
	out := []string{locale}
	switch fb {
	case FallbackNone:
		return out
	case FallbackDefault:
		if l.Default != "" {
			out = append(out, l.Default)
		}
		return out
	default: // FallbackChain
		seen := map[string]bool{locale: true}
		for _, cand := range l.Fallbacks[locale] {
			if !seen[cand] {
				seen[cand] = true
				out = append(out, cand)
			}
		}
		if l.Default != "" && !seen[l.Default] {
			out = append(out, l.Default)
		}
		return out
	}
}

func checkLocales(l Locales) error {
	if l.Default == "" && len(l.Supported) == 0 && len(l.Fallbacks) == 0 {
		return nil
	}
	if l.Default == "" {
		return fmt.Errorf("locales: default is required")
	}
	if len(l.Supported) == 0 {
		return fmt.Errorf("locales: supported must list at least the default locale")
	}
	supported := make(map[string]bool, len(l.Supported))
	for _, loc := range l.Supported {
		if loc == "" {
			return fmt.Errorf("locales: supported contains an empty locale")
		}
		supported[loc] = true
	}
	if !supported[l.Default] {
		return fmt.Errorf("locales: default %q is not in supported", l.Default)
	}
	for _, src := range slices.Sorted(maps.Keys(l.Fallbacks)) {
		if !supported[src] {
			return fmt.Errorf("locales: fallback source %q is not in supported", src)
		}
		for _, dst := range l.Fallbacks[src] {
			if !supported[dst] {
				return fmt.Errorf("locales: fallback target %q for %q is not in supported", dst, src)
			}
			if dst == src {
				return fmt.Errorf("locales: fallback for %q references itself", src)
			}
		}
	}
	// Detect cycles in fallback chains.
	for _, start := range slices.Sorted(maps.Keys(l.Fallbacks)) {
		if hasFallbackCycle(l.Fallbacks, start, map[string]bool{}, map[string]bool{}) {
			return fmt.Errorf("locales: fallback cycle detected starting at %q", start)
		}
	}
	return nil
}

func hasFallbackCycle(chains map[string][]string, cur string, visiting, visited map[string]bool) bool {
	if visiting[cur] {
		return true
	}
	if visited[cur] {
		return false
	}
	visiting[cur] = true
	for _, next := range chains[cur] {
		if hasFallbackCycle(chains, next, visiting, visited) {
			return true
		}
	}
	visiting[cur] = false
	visited[cur] = true
	return false
}

func checkCollectionLocalisation(locales Locales, cname string, c Collection) error {
	p := c.Localisation
	switch p.Mode {
	case "", LocaleModeShared, LocaleModeFields, LocaleModeDocument:
	default:
		return fmt.Errorf("collection %q: unknown localisation mode %q", cname, p.Mode)
	}
	for label, fb := range map[string]string{"fallback": p.Fallback, "public_fallback": p.PublicFallback} {
		switch fb {
		case "", FallbackNone, FallbackDefault, FallbackChain:
		default:
			return fmt.Errorf("collection %q: unknown localisation %s %q", cname, label, fb)
		}
	}
	eff := p.Effective()
	hasLocalizedField := false
	for fname, f := range c.Fields {
		if f.Localized {
			hasLocalizedField = true
			if eff.Mode != LocaleModeFields {
				return fmt.Errorf("collection %s field %s: localized requires localisation.mode %q", cname, fname, LocaleModeFields)
			}
		}
	}
	if (eff.Mode != LocaleModeShared || hasLocalizedField) && locales.Default == "" {
		return fmt.Errorf("collection %q: localisation requires top-level locales configuration", cname)
	}
	return nil
}
