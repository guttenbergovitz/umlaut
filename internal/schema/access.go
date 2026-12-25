package schema

import (
	"fmt"
	"regexp"
)

// ImplicitPattern is the access pattern every collection has: its records in ID order (ADR 0052).
// It is the primary key order, so it needs no declared index. A declared pattern may not use this name.
const ImplicitPattern = "all"

// MaxPatterns is how many access patterns one collection may declare: each is one index (ADR 0052).
const MaxPatterns = 3

// Page sizes are in records. The default and the maximum follow ADR 0052.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// AccessPattern is one read a collection supports: records equal to the given fields, in the order of
// one field. A list read must name a pattern; any other read is refused (ADR 0052).
type AccessPattern struct {
	Name string `yaml:"name"`
	// Equal lists the fields a read filters on by equality. Every one must be given.
	Equal []string `yaml:"equal"`
	// Sort names the field the pattern orders by. Empty orders by ID.
	Sort string `yaml:"sort"`
	// Direction is "asc" (the default) or "desc".
	Direction string `yaml:"direction"`
}

// ListLimits bound the list reads of a collection.
type ListLimits struct {
	PageSize    int      `yaml:"page_size"`
	MaxPageSize int      `yaml:"max_page_size"`
	Show        []string `yaml:"show"`
}

var patternName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Pattern returns the access pattern with this name: a declared one, or the implicit one.
func (c Collection) Pattern(name string) (AccessPattern, bool) {
	if name == ImplicitPattern {
		return AccessPattern{Name: ImplicitPattern}, true
	}
	for _, p := range c.AccessPatterns {
		if p.Name == name {
			return p, true
		}
	}
	return AccessPattern{}, false
}

// EffectiveList is the list limits with the defaults applied.
func (c Collection) EffectiveList() ListLimits {
	l := c.List
	if l.PageSize == 0 {
		l.PageSize = DefaultPageSize
	}
	if l.MaxPageSize == 0 {
		l.MaxPageSize = MaxPageSize
	}
	return l
}

// filterable reports whether a field of this type can be filtered by equality (ADR 0052).
func filterable(t FieldType) bool {
	switch t {
	case Text, Number, Integer, Email, URL, Boolean, Select, Date, Datetime, Slug, Relation:
		return true
	}
	return false
}

// sortable reports whether a field of this type can be ordered (ADR 0052). A relation is not
// ordered: its value is an identifier, not a meaningful order.
func sortable(t FieldType) bool {
	switch t {
	case Text, Number, Integer, Email, URL, Boolean, Select, Date, Datetime, Slug:
		return true
	}
	return false
}

// checkAccess holds the declared access patterns and list limits of a collection to ADR 0052.
func checkAccess(cname string, c Collection) error {
	if len(c.AccessPatterns) > MaxPatterns {
		return fmt.Errorf("collection %q: at most %d access patterns, got %d", cname, MaxPatterns, len(c.AccessPatterns))
	}
	if c.Singleton && len(c.AccessPatterns) > 0 {
		return fmt.Errorf("collection %q: a singleton has no list, so it cannot declare access patterns", cname)
	}
	seen := map[string]bool{}
	for _, p := range c.AccessPatterns {
		if err := checkPattern(cname, c, p, seen); err != nil {
			return err
		}
		seen[p.Name] = true
	}
	return checkListLimits(cname, c)
}

func checkPattern(cname string, c Collection, p AccessPattern, seen map[string]bool) error {
	switch {
	case !patternName.MatchString(p.Name):
		return fmt.Errorf("collection %q: access pattern name %q must be lower-case letters, digits or underscores", cname, p.Name)
	case p.Name == ImplicitPattern:
		return fmt.Errorf("collection %q: %q is the implicit pattern and cannot be declared", cname, ImplicitPattern)
	case seen[p.Name]:
		return fmt.Errorf("collection %q: access pattern %q is declared twice", cname, p.Name)
	case len(p.Equal) == 0 && p.Sort == "":
		return fmt.Errorf("collection %q: access pattern %q must filter or sort", cname, p.Name)
	case p.Direction != "" && p.Direction != "asc" && p.Direction != "desc":
		return fmt.Errorf("collection %q: access pattern %q direction must be asc or desc", cname, p.Name)
	}
	for _, f := range p.Equal {
		fld, ok := c.Fields[f]
		if !ok {
			return fmt.Errorf("collection %q: access pattern %q filters on unknown field %q", cname, p.Name, f)
		}
		if !filterable(fld.Type) || (fld.Type == Select && fld.Multiple) {
			return fmt.Errorf("collection %q: access pattern %q cannot filter on %q, a %s field", cname, p.Name, f, fld.Type)
		}
	}
	if p.Sort != "" {
		fld, ok := c.Fields[p.Sort]
		if !ok {
			return fmt.Errorf("collection %q: access pattern %q sorts on unknown field %q", cname, p.Name, p.Sort)
		}
		if !sortable(fld.Type) || fld.Multiple {
			return fmt.Errorf("collection %q: access pattern %q cannot sort on %q, a %s field", cname, p.Name, p.Sort, fld.Type)
		}
	}
	return nil
}

func checkListLimits(cname string, c Collection) error {
	l := c.EffectiveList()
	if l.MaxPageSize < 1 || l.MaxPageSize > MaxPageSize {
		return fmt.Errorf("collection %q: list max_page_size must be from 1 to %d", cname, MaxPageSize)
	}
	if l.PageSize < 1 || l.PageSize > l.MaxPageSize {
		return fmt.Errorf("collection %q: list page_size must be from 1 to max_page_size (%d)", cname, l.MaxPageSize)
	}
	for _, f := range l.Show {
		if _, ok := c.Fields[f]; !ok {
			return fmt.Errorf("collection %q: list shows unknown field %q", cname, f)
		}
	}
	return nil
}
