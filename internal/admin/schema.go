package admin

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// schemaView is the schema page: every loaded type with its fields, as the server enforces them.
type schemaView struct {
	Types []schemaType
}

// schemaType is one collection on the schema page.
type schemaType struct {
	Source string
	Name   string
	Title  string
	Flags  []string
	Label  string
	Fields []schemaField
}

// schemaField is one field of a collection. Detail says what the field holds beyond its type.
type schemaField struct {
	Name     string
	Type     string
	Required bool
	Detail   string
}

// schemaPage shows the content model the server loaded. The model is the same one the API and the
// editor enforce, and it is read only. Only users.manage may see it, as with the other pages that
// describe the installation.
func (h *handler) schemaPage(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if !identity.Can(s.user, identity.PermUsersManage) {
		h.fail(w, r, "", errNotAllowed)
		return
	}
	var v schemaView
	for _, name := range slices.Sorted(slices.Values(h.data.TypeNames())) {
		coll, err := h.data.Type(name)
		if err != nil {
			h.fail(w, r, "", fmt.Errorf("load type %s: %w", name, err))
			return
		}
		v.Types = append(v.Types, describeType(name, coll))
	}
	h.page(w, r, http.StatusOK, "Schema", "schema", schemaBody(v))
}

// describeType turns a collection into what the schema page shows.
func describeType(name string, coll schema.Collection) schemaType {
	t := schemaType{Name: name, Title: schema.DisplayName(coll.Name, name), Label: coll.Label, Source: coll.Source}
	if coll.Singleton {
		t.Flags = append(t.Flags, "singleton")
	}
	if coll.Taxonomy {
		t.Flags = append(t.Flags, "taxonomy")
	}
	if coll.Hierarchical {
		t.Flags = append(t.Flags, "hierarchical")
	}
	for _, fname := range coll.FieldNames() {
		f := coll.Fields[fname]
		t.Fields = append(t.Fields, schemaField{Name: fname, Type: fieldType(f), Required: f.Required, Detail: fieldDetail(f)})
	}
	return t
}

// fieldType names a field's type, with its target for a relation.
func fieldType(f schema.Field) string {
	if f.Type == schema.Menu && len(f.To) > 0 {
		return "menu → " + strings.Join(f.To, ", ")
	}
	if f.Type != schema.Relation {
		return string(f.Type)
	}
	if f.Multiple {
		return "relation → " + f.Target() + " (many)"
	}
	return "relation → " + f.Target()
}

// fieldDetail says what the field holds beyond its type: its limits, its options, its sub-fields.
func fieldDetail(f schema.Field) string {
	var parts []string
	if f.Type == schema.Menu {
		parts = append(parts, fmt.Sprintf("%d levels", f.Depth()))
	}
	if f.MaxLength > 0 {
		parts = append(parts, fmt.Sprintf("max %d characters", f.MaxLength))
	}
	if len(f.Options) > 0 {
		parts = append(parts, "options: "+strings.Join(f.Options.Values(), ", "))
	}
	if f.ReadOnly {
		parts = append(parts, "read-only in the panel")
	}
	if f.From != "" {
		parts = append(parts, "generated from "+f.From)
	}
	if f.Repeatable {
		if f.MaxItems > 0 {
			parts = append(parts, fmt.Sprintf("list, up to %d", f.MaxItems))
		} else {
			parts = append(parts, "list")
		}
	}
	if len(f.Fields) > 0 {
		parts = append(parts, "fields: "+strings.Join(slices.Sorted(maps.Keys(f.Fields)), ", "))
	}
	if len(f.Blocks) > 0 {
		parts = append(parts, "blocks: "+strings.Join(slices.Sorted(maps.Keys(f.Blocks)), ", "))
	}
	return strings.Join(parts, "; ")
}
