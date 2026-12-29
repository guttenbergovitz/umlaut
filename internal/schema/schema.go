// Package schema loads the content model and validates records against it.
// The model format is the contract in contracts/content-types.example.yaml (ADR 0004).
package schema

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/guttenbergovitz/umlaut/internal/embed"
	"github.com/guttenbergovitz/umlaut/internal/richtext"
)

// FieldType names the kind of value a field holds.
type FieldType string

const (
	Text     FieldType = "text"
	Textarea FieldType = "textarea"
	Number   FieldType = "number"
	Boolean  FieldType = "boolean"
	Select   FieldType = "select"
	Date     FieldType = "date"
	Datetime FieldType = "datetime"
	Slug     FieldType = "slug"
	// Integer is a whole number; Email one address; URL an absolute http or https address.
	Integer FieldType = "integer"
	Email   FieldType = "email"
	URL     FieldType = "url"
	// Relation holds the ID of a record of the collection named by To (ADR 0015).
	Relation FieldType = "relation"
	// Group holds a list of entries, each an object of the fields declared under Fields (one level).
	Group FieldType = "group"
	// Blocks holds a list of entries; each names its block with "type" and follows that block's fields.
	Blocks FieldType = "blocks"
	// RichText holds a validated ProseMirror JSON document tree (ADR 0030).
	RichText FieldType = "richtext"
	// Image holds the ID of an image record in the built-in media library (ADR 0053).
	Image FieldType = "image"
	// File holds the ID of any record in the built-in media library (ADR 0053).
	File FieldType = "file"
	// Table holds one table, as a rich text document with a single table node (ADR 0031).
	Table FieldType = "table"
	// Video holds one YouTube or Vimeo video, as the embed node in rich text does (ADR 0065).
	Video FieldType = "video"
	// Menu holds a navigation menu: a tree of labelled links (ADR 0077).
	Menu FieldType = "menu"
)

// IsMediaRef reports whether the field references records in the built-in media library.
func (f Field) IsMediaRef() bool {
	return f.Type == Image || f.Type == File
}

// takesSeveral reports whether the field chooses several values that max_items can bound.
func (f Field) takesSeveral() bool {
	return f.Multiple && (f.Type == Select || f.IsMediaRef())
}

// Target returns the target collection name for relation, image, and file fields.
func (f Field) Target() string {
	if f.IsMediaRef() {
		return MediaType
	}
	if len(f.To) == 0 {
		return ""
	}
	return f.To[0]
}

// slugPattern allows lowercase words joined by single hyphens.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Field describes one field of a collection.
type Field struct {
	Type      FieldType `yaml:"type"`
	Required  bool      `yaml:"required"`
	MaxLength int       `yaml:"max_length"`
	// Options lists the values a select field accepts. Only select uses it.
	Options Choices `yaml:"options"`
	// To names the collection a relation points at, or the collections a menu may link to.
	To Names `yaml:"to"`
	// MaxDepth is how many levels a menu may have; see Depth. Locales are the languages its labels
	// may be in, which Load fills in. Only menu uses them (ADR 0077).
	MaxDepth int     `yaml:"max_depth"`
	Locales  Locales `yaml:"-"`
	// Multiple lets a relation hold a list of distinct record IDs instead of one.
	Multiple bool `yaml:"multiple"`
	// Filter holds equality conditions a chosen record of the target must meet (ADR 0024). Only
	// relation uses it.
	Filter map[string]any `yaml:"filter"`
	// From names the text field a slug is generated from when the slug is not given.
	From string `yaml:"from"`
	// Repeatable holds a list of values of the field's type. MaxItems caps its length; 0 means no cap.
	Repeatable bool `yaml:"repeatable"`
	MaxItems   int  `yaml:"max_items"`
	// Fields declares the keys of each entry of a group. Only group uses it.
	Fields map[string]Field `yaml:"fields"`
	// Blocks declares the block types of a blocks field, each with its own fields.
	Blocks map[string]Field `yaml:"blocks"`
	// Order lists Fields or Blocks as the model file writes them; see FieldNames and BlockNames.
	Order []string `yaml:"-"`
	// Label is the human-readable caption shown in the admin editor (defaults to the field name).
	Label string `yaml:"label"`
	// Help is optional guidance shown beneath the field in the admin editor.
	Help string `yaml:"help"`
	// Hidden omits the field from the admin editor without removing it from the schema or API.
	Hidden bool `yaml:"hidden"`
	// ReadOnly shows a top-level field in the admin editor without letting anyone change it there. The
	// API may still set it.
	ReadOnly bool `yaml:"read_only"`
	// Localized marks a field that accepts per-locale overlays in fields mode (ADR 0032, ADR 0033).
	Localized bool `yaml:"localized"`
	// Placement "sidebar" shows the field beside the record form instead of in it.
	Placement string `yaml:"placement"`
	// Tab names the editor tab a top-level field sits on; it changes only the panel (ADR 0061).
	Tab string `yaml:"tab"`
	// Section names the collapsible box neighbouring fields share in the editor (ADR 0066).
	Section string `yaml:"section"`
	// The options of a table field: what its cells hold (text, link), where its header cells are
	// (none, row, column, both), its size limits and whether it has a caption.
	Cells      []string `yaml:"cells"`
	Header     string   `yaml:"header"`
	MaxRows    int      `yaml:"max_rows"`
	MaxColumns int      `yaml:"max_columns"`
	Caption    bool     `yaml:"caption"`
	// Default fills the field of a new record that does not give it. Min and Max bound a number.
	// Accept lists the file formats an image or file field takes.
	Accept  []string `yaml:"accept"`
	Default any      `yaml:"default"`
	Min     *float64 `yaml:"min"`
	Max     *float64 `yaml:"max"`
}

// DisplayLabel returns the field's configured label, or fallback when none is set.
func (f Field) DisplayLabel(fallback string) string {
	if f.Label != "" {
		return f.Label
	}
	return fallback
}

// LookupSlug names the field a record is publicly found by: the slug field called slug, or else the
// first slug field declared (ADR 0038). It is empty when the collection has none.
func (c Collection) LookupSlug() string {
	if c.Fields["slug"].Type == Slug {
		return "slug"
	}
	for _, name := range c.FieldNames() {
		if c.Fields[name].Type == Slug {
			return name
		}
	}
	return ""
}

// Collection is a named set of fields.
type Collection struct {
	Name string `yaml:"name"`
	// Icon names a symbol of the panel's set for the sidebar; unknown ones are ignored (ADR 0068).
	Icon   string           `yaml:"icon"`
	Fields map[string]Field `yaml:"fields"`
	// Order lists the fields as the model file writes them; see FieldNames.
	Order []string `yaml:"-"`
	// Source is the collection as the model file writes it; empty for a built-in one.
	Source string `yaml:"-"`
	// Taxonomy marks a vocabulary of terms that content refers to (ADR 0015).
	Taxonomy bool `yaml:"taxonomy"`
	// Hierarchical taxonomies form trees: each term has at most one parent term, and
	// the parent chain must not loop. It needs a single relation field named parent.
	Hierarchical bool `yaml:"hierarchical"`
	// Label names the field, or gives a pattern of {field} placeholders, that shows a record.
	Label string `yaml:"label"`
	// Singleton types hold at most one record (ADR 0014).
	Singleton bool `yaml:"singleton"`
	// SEO adds the standard search-engine metadata fields (ADR 0053).
	SEO bool `yaml:"seo"`
	// PreviewURL is where the editor opens a draft in the site (ADR 0058).
	PreviewURL string `yaml:"preview_url"`
	// Workflow "approval" lets a draft be published only once someone else approved it (ADR 0067).
	Workflow string `yaml:"workflow"`
	// Localisation configures translation mode and fallback rules for this collection (ADR 0033).
	Localisation LocalisationPolicy `yaml:"localisation"`
	// AccessPatterns are the reads a list may name (ADR 0052). The implicit pattern "all" always exists.
	AccessPatterns []AccessPattern `yaml:"access_patterns"`
	// List bounds the list reads of this collection (ADR 0052).
	List ListLimits `yaml:"list"`
}

// Model is the whole content model.
type Model struct {
	Locales     Locales               `yaml:"locales"`
	Collections map[string]Collection `yaml:"collections"`
}

// FieldError reports one invalid field in a record.
type FieldError struct {
	Field   string
	Message string
	// Entry and Sub say where inside a group or blocks field the problem is: the 1-based item and
	// the field in it. Both are empty otherwise. Message names them too, for a plain reading.
	Entry int
	Sub   string
}

func (e FieldError) Error() string { return e.Field + ": " + e.Message }

// Load parses and checks a content model. Unknown keys are rejected so that a
// misspelt option fails loudly instead of being ignored.
func Load(data []byte) (*Model, error) {
	var model Model
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&model); err != nil {
		return nil, fmt.Errorf("parse content model: %w", err)
	}
	if len(model.Collections) == 0 {
		return nil, errors.New("content model has no collections")
	}
	if err := checkLocales(model.Locales); err != nil {
		return nil, err
	}
	if _, ok := model.Collections[MediaType]; ok {
		return nil, fmt.Errorf("collection %q: the name is reserved for the built-in media type (ADR 0049)", MediaType)
	}
	nodes := fieldNodes(data)
	sources := Definitions(data, "collections")
	// Names are visited in order so that the same bad model always reports the same first error.
	for _, cname := range slices.Sorted(maps.Keys(model.Collections)) {
		c := model.Collections[cname]
		node := nodes[cname]
		c.Order = keepOrder(c.Fields, &node)
		c.Source = sources[cname]
		model.Collections[cname] = c
		if c.SEO {
			if err := applySEOPreset(cname, &c); err != nil {
				return nil, err
			}
			model.Collections[cname] = c
		}
		if c.PreviewURL != "" {
			if err := CheckPreviewURL(c.PreviewURL); err != nil {
				return nil, fmt.Errorf("collection %q: preview_url: %w", cname, err)
			}
		}
		// A hierarchical taxonomy gets its parent field without it being written.
		if _, written := c.Fields["parent"]; c.Taxonomy && c.Hierarchical && !written {
			if c.Fields == nil {
				c.Fields = map[string]Field{}
			}
			c.Fields["parent"] = Field{Type: Relation, To: Names{cname}}
			c.Order = append(c.Order, "parent")
			model.Collections[cname] = c
		}
		for name, f := range c.Fields {
			if f.Type == Menu {
				f.Locales = model.Locales
				c.Fields[name] = f
			}
		}
		if err := checkCollection(&model, cname, c); err != nil {
			return nil, err
		}
	}
	model.Collections[MediaType] = builtinMedia()
	return &model, nil
}

// checkCollection checks what a collection declares as a whole: its label, its taxonomy shape and
// each of its fields.
// reservedNames are collection names the admin panel uses for its own fixed paths (ADR 0020).
var reservedNames = map[string]bool{
	"assets": true, "audit": true, "login": true, "logout": true, "users": true, "roles": true, "password-reset": true,
	MediaType: true,
}

// MediaType is the built-in collection of uploaded files (ADR 0049).
const MediaType = "media"

// builtinMedia is the media collection every model has. Its file fields (filename, mime, bytes,
// width, height) are set only by an upload.
func builtinMedia() Collection {
	return Collection{
		Name: "Media", Label: "title", Fields: map[string]Field{
			"title":    {Type: Text, Required: true, MaxLength: 200},
			"alt":      {Type: Text, MaxLength: 500},
			"focal_x":  {Type: Number},
			"focal_y":  {Type: Number},
			"crop_x":   {Type: Number},
			"crop_y":   {Type: Number},
			"crop_w":   {Type: Number},
			"crop_h":   {Type: Number},
			"filename": {Type: Text},
			"mime":     {Type: Text},
			"bytes":    {Type: Number},
			"width":    {Type: Number},
			"height":   {Type: Number},
		}}
}

// seoPresetFields are the optional metadata fields added when a collection declares seo: true.
func seoPresetFields() map[string]Field {
	return map[string]Field{
		"seo_title":       {Type: Text, MaxLength: 70},
		"seo_description": {Type: Textarea, MaxLength: 160},
		"seo_canonical":   {Type: Text, MaxLength: 2048},
		"seo_noindex":     {Type: Boolean},
	}
}

func applySEOPreset(cname string, c *Collection) error {
	if c.Fields == nil {
		c.Fields = map[string]Field{}
	}
	preset := seoPresetFields()
	for _, name := range slices.Sorted(maps.Keys(preset)) {
		if _, exists := c.Fields[name]; exists {
			return fmt.Errorf("collection %q: field %q collides with seo preset", cname, name)
		}
		c.Fields[name] = preset[name]
	}
	return nil
}

func checkCollection(model *Model, cname string, c Collection) error {
	if reservedNames[cname] {
		return fmt.Errorf("collection %q: the name is reserved for an admin path (ADR 0020)", cname)
	}
	if c.Workflow != "" && c.Workflow != "approval" {
		return fmt.Errorf("collection %q: unknown workflow %q", cname, c.Workflow)
	}
	if c.Label != "" {
		if err := checkLabel(cname, c); err != nil {
			return err
		}
	}
	if err := checkCollectionLocalisation(model.Locales, cname, c); err != nil {
		return err
	}
	if err := checkTaxonomy(cname, c); err != nil {
		return err
	}
	if err := checkAccess(cname, c); err != nil {
		return err
	}
	for _, fname := range slices.Sorted(maps.Keys(c.Fields)) {
		if err := checkField(model, cname, c, fname, c.Fields[fname]); err != nil {
			return err
		}
	}
	return nil
}

// checkTaxonomy holds a hierarchical taxonomy to its shape: a taxonomy whose only relation is a
// parent pointing at itself.
func checkTaxonomy(cname string, c Collection) error {
	if !c.Hierarchical {
		return nil
	}
	if !c.Taxonomy {
		return fmt.Errorf("collection %s: hierarchical needs taxonomy", cname)
	}
	parent, ok := c.Fields["parent"]
	if !ok || parent.Type != Relation || parent.Target() != cname || parent.Multiple {
		return fmt.Errorf("collection %s: a hierarchical taxonomy needs a single relation field parent to %s", cname, cname)
	}
	return nil
}

// checkField checks one field: its type and the options that type needs, then the modifiers that
// apply to every type.
func checkField(model *Model, cname string, c Collection, fname string, f Field) error {
	if err := checkFieldType(model, cname, c, fname, f); err != nil {
		return err
	}
	if err := checkAccept(cname, fname, f); err != nil {
		return err
	}
	if err := checkDefaults(cname, fname, f); err != nil {
		return err
	}
	if f.ReadOnly && f.Hidden {
		return fmt.Errorf("collection %s field %s: set only one of hidden and read_only", cname, fname)
	}
	if f.Tab != "" && f.Placement == "sidebar" {
		return fmt.Errorf("collection %s field %s: a sidebar field has no tab", cname, fname)
	}
	if f.Section != "" && f.Placement == "sidebar" {
		return fmt.Errorf("collection %s field %s: a sidebar field has no section", cname, fname)
	}
	switch {
	case f.Filter != nil && f.Type != Relation:
		return fmt.Errorf("collection %s field %s: filter applies only to relation", cname, fname)
	case f.Placement != "" && f.Placement != "sidebar":
		return fmt.Errorf("collection %s field %s: placement can only be sidebar", cname, fname)
	case f.MaxItems < 0:
		return fmt.Errorf("collection %s field %s: max_items cannot be negative", cname, fname)
	case f.MaxItems > 0 && !f.Repeatable && !f.takesSeveral():
		return fmt.Errorf("collection %s field %s: max_items applies only to repeatable fields and to multiple selects, images and files", cname, fname)
	case f.Repeatable && (f.Type == Relation || f.Type == Slug || f.IsMediaRef()):
		return fmt.Errorf("collection %s field %s: %s cannot be repeatable; use multiple for references", cname, fname, f.Type)
	case f.Multiple && f.Type != Relation && !f.IsMediaRef() && f.Type != Select:
		return fmt.Errorf("collection %s field %s: multiple applies only to select, relation, image or file", cname, fname)
	case len(f.To) > 0 && f.Type != Relation && f.Type != Menu:
		return fmt.Errorf("collection %s field %s: to applies only to relation and menu", cname, fname)
	case f.MaxDepth != 0 && f.Type != Menu:
		return fmt.Errorf("collection %s field %s: max_depth applies only to menu", cname, fname)
	case f.Type != Table && f.hasTableOptions():
		return fmt.Errorf("collection %s field %s: cells, header, max_rows, max_columns and caption apply only to a table", cname, fname)
	case f.MaxLength < 0:
		return fmt.Errorf("collection %s field %s: max_length must not be negative", cname, fname)
	}
	return nil
}

// checkFieldType checks what each field type needs: groups and repeatable blocks with fields,
// select options, a slug's source, a relation's target.
func checkFieldType(model *Model, cname string, c Collection, fname string, f Field) error {
	switch f.Type {
	case Text, Textarea, Number, Integer, Email, URL, Boolean, Date, Datetime, RichText, Image, File, Video:
		return nil
	case Table:
		return checkTableOptions(cname, fname, f)
	case Menu:
		return checkMenuOptions(model, cname, fname, f)
	case Blocks:
		return checkBlocks(model, cname, fname, f)
	case Group:
		if len(f.Fields) == 0 {
			return fmt.Errorf("collection %s field %s: group needs fields", cname, fname)
		}
		return checkEntryFields(model, cname, fname, f.Fields)
	case Select:
		return checkSelect(cname, fname, f)
	case Slug:
		if f.From == "" {
			return nil
		}
		src, ok := c.Fields[f.From]
		if !ok || src.Type != Text {
			return fmt.Errorf("collection %s field %s: from must name a text field of the collection", cname, fname)
		}
		return nil
	case Relation:
		if len(f.To) == 0 {
			return fmt.Errorf("collection %s field %s: relation needs a target", cname, fname)
		}
		if len(f.To) > 1 {
			return fmt.Errorf("collection %s field %s: a relation has one target; only a menu takes several", cname, fname)
		}
		target, ok := model.Collections[f.Target()]
		if !ok {
			return fmt.Errorf("collection %s field %s: relation target %q is not a collection", cname, fname, f.Target())
		}
		return checkRelationFilter(cname, fname, f.Target(), target, f.Filter)
	default:
		return fmt.Errorf("collection %s field %s: unknown type %q", cname, fname, f.Type)
	}
}

// checkSelect checks that a select has options and names each once.
func checkSelect(cname, fname string, f Field) error {
	if len(f.Options) == 0 {
		return fmt.Errorf("collection %s field %s: select needs options", cname, fname)
	}
	seen := map[string]bool{}
	for _, o := range f.Options {
		if seen[o.Value] {
			return fmt.Errorf("collection %s field %s: option %q is listed twice", cname, fname, o.Value)
		}
		seen[o.Value] = true
	}
	return nil
}

// checkBlocks checks a blocks field: repeatable, with at least one block, each block with fields.
func checkBlocks(model *Model, cname, fname string, f Field) error {
	if !f.Repeatable {
		return fmt.Errorf("collection %s field %s: blocks must be repeatable", cname, fname)
	}
	if len(f.Blocks) == 0 {
		return fmt.Errorf("collection %s field %s: blocks needs at least one block", cname, fname)
	}
	for _, bname := range slices.Sorted(maps.Keys(f.Blocks)) {
		b := f.Blocks[bname]
		if len(b.Fields) == 0 {
			return fmt.Errorf("collection %s field %s: block %s needs fields", cname, fname, bname)
		}
		if err := checkEntryFields(model, cname, fname+"."+bname, b.Fields); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks a record against the collection. It returns every problem it
// finds, ordered by field name. Fields that are not in the collection are not
// reported here; the API layer rejects them.
func (c Collection) Validate(record map[string]any) []FieldError {
	names := make([]string, 0, len(c.Fields))
	for name := range c.Fields {
		names = append(names, name)
	}
	sort.Strings(names)

	var errs []FieldError
	for _, name := range names {
		f := c.Fields[name]
		v, present := record[name]
		if !present || v == nil || v == "" {
			if f.Required {
				errs = append(errs, FieldError{Field: name, Message: "is required"})
			}
			continue
		}
		// A section reports every failing field of every item, so each can be shown in place.
		if items, ok := v.([]any); ok && (f.Type == Group || f.Type == Blocks) && f.Repeatable && (f.MaxItems == 0 || len(items) <= f.MaxItems) {
			errs = append(errs, itemErrors(name, f, items)...)
			continue
		}
		if _, one := v.(map[string]any); one && f.Type == Group && !f.Repeatable {
			for _, p := range entryProblems(f, v) {
				fe := FieldError{Field: name, Message: p.msg}
				if p.sub != "" {
					fe.Entry, fe.Sub = 1, p.sub
				}
				errs = append(errs, fe)
			}
			continue
		}
		if f.Type == Menu {
			for _, msg := range menuProblems(f, v) {
				errs = append(errs, FieldError{Field: name, Message: msg})
			}
			continue
		}
		if msg := checkValue(f, v); msg != "" {
			errs = append(errs, FieldError{Field: name, Message: msg})
		}
	}
	return errs
}

// itemErrors lists the problems of the items of a group or blocks field.
func itemErrors(name string, f Field, items []any) []FieldError {
	var errs []FieldError
	for i, item := range items {
		var found []entryProblem
		if f.Type == Blocks {
			found = blockProblems(f, item)
		} else {
			found = entryProblems(f, item)
		}
		for _, p := range found {
			fe := FieldError{Field: name, Message: fmt.Sprintf("item %d %s", i+1, p.msg)}
			if p.sub != "" {
				fe.Entry, fe.Sub = i+1, p.sub
			}
			errs = append(errs, fe)
		}
	}
	return errs
}

// entryProblem is one thing wrong with an entry; sub names the field, when it is one the model has.
type entryProblem struct{ sub, msg string }

func checkValue(f Field, v any) string {
	if f.Type == Group && !f.Repeatable {
		return checkEntry(f, v)
	}
	if f.Type == Blocks && !f.Repeatable {
		return checkBlock(f, v)
	}
	if f.Repeatable {
		items, ok := v.([]any)
		if !ok {
			return "expected a list of " + string(f.Type) + " values"
		}
		if f.MaxItems > 0 && len(items) > f.MaxItems {
			return fmt.Sprintf("has more than %d items", f.MaxItems)
		}
		one := f
		one.Repeatable, one.MaxItems = false, 0
		for i, item := range items {
			if msg := checkValue(one, item); msg != "" {
				return fmt.Sprintf("item %d %s", i+1, msg)
			}
		}
		return ""
	}
	if (f.Type == Relation || f.IsMediaRef()) && f.Multiple {
		return checkRelationList(v)
	}
	if f.Type == Select && f.Multiple {
		return checkChoices(f, v)
	}
	if n, ok := asFloat(v); ok && (f.Type == Number || f.Type == Integer) {
		if f.Min != nil && n < *f.Min {
			return fmt.Sprintf("is below %v", *f.Min)
		}
		if f.Max != nil && n > *f.Max {
			return fmt.Sprintf("is above %v", *f.Max)
		}
	}
	switch f.Type {
	case Integer:
		if n, ok := asFloat(v); !ok || n != math.Trunc(n) || math.Abs(n) > 1<<53 {
			return "expected a whole number"
		}
	case Email, URL:
		return checkAddress(f, v)
	case Text, Textarea, Relation, Image, File:
		s, ok := v.(string)
		if !ok {
			return "expected " + string(f.Type) + " (a string)"
		}
		if f.MaxLength > 0 && utf8.RuneCountInString(s) > f.MaxLength {
			return fmt.Sprintf("is longer than %d characters", f.MaxLength)
		}
	case Number:
		switch v.(type) {
		case float64, int, int64:
		default:
			return "expected number"
		}
	case Boolean:
		if _, ok := v.(bool); !ok {
			return "expected boolean"
		}
	case Select:
		s, ok := v.(string)
		if !ok {
			return "expected a string"
		}
		if f.Options.Has(s) {
			return ""
		}
		return "is not one of the options"
	case Date:
		s, ok := v.(string)
		if !ok {
			return "expected a date (YYYY-MM-DD)"
		}
		if _, err := time.Parse("2006-01-02", s); err != nil {
			return "expected a date (YYYY-MM-DD)"
		}
	case Datetime:
		s, ok := v.(string)
		if !ok || len(s) == 0 || s[len(s)-1] != 'Z' {
			return "expected a UTC datetime (RFC 3339, ending in Z)"
		}
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			return "expected a UTC datetime (RFC 3339, ending in Z)"
		}
	case Slug:
		s, ok := v.(string)
		if !ok || !slugPattern.MatchString(s) {
			return "expected a slug (lowercase letters, digits and single hyphens)"
		}
		if f.MaxLength > 0 && len(s) > f.MaxLength {
			return fmt.Sprintf("is longer than %d characters", f.MaxLength)
		}
	case Table:
		return checkTable(f, v)
	case Video:
		return checkVideo(v)
	case RichText:
		if err := richtext.Validate(v); err != nil {
			return err.Error()
		}
	}
	return ""
}

// checkChoices checks a multiple select: a list of distinct options.
func checkChoices(f Field, v any) string {
	items, ok := v.([]any)
	if !ok {
		return "expected a list of options"
	}
	if f.MaxItems > 0 && len(items) > f.MaxItems {
		return fmt.Sprintf("too many options chosen (at most %d)", f.MaxItems)
	}
	if f.Required && len(items) == 0 {
		return "is required"
	}
	seen := map[string]bool{}
	for _, item := range items {
		s, ok := item.(string)
		if !ok || !f.Options.Has(s) {
			return "is not one of the options"
		}
		if seen[s] {
			return "names an option twice"
		}
		seen[s] = true
	}
	return ""
}

// checkAddress checks an email or url field. Only http and https addresses pass, so a stored link
// can never run script where a site renders it.
func checkAddress(f Field, v any) string {
	s, ok := v.(string)
	if !ok {
		return "expected a string"
	}
	if f.MaxLength > 0 && utf8.RuneCountInString(s) > f.MaxLength {
		return fmt.Sprintf("is longer than %d characters", f.MaxLength)
	}
	if f.Type == Email {
		if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
			return "expected an email address"
		}
		return ""
	}
	if u, err := url.Parse(s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "expected an http or https address"
	}
	return ""
}

// ParseFilter turns the text of a filter into the typed value of the named field, the
// way the field would hold it. It returns the reason when the text cannot be that value.
func (c Collection) ParseFilter(name, raw string) (any, string) {
	f, ok := c.Fields[name]
	if !ok {
		return nil, "is not a field of this type"
	}
	var v any = raw
	switch f.Type {
	case Number, Integer:
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, "expected number"
		}
		v = n
	case Boolean:
		switch raw {
		case "true":
			v = true
		case "false":
			v = false
		default:
			return nil, "expected boolean"
		}
	}
	if msg := checkValue(f, v); msg != "" {
		return nil, msg
	}
	return v, ""
}

// checkRelationList checks a multiple relation's value: a list of distinct, non-empty IDs.
// Whether each ID names a record is checked by the content service.
func checkRelationList(v any) string {
	var items []any
	switch x := v.(type) {
	case []any:
		items = x
	case []string:
		for _, id := range x {
			items = append(items, id)
		}
	default:
		return "expected relation list (an array of record IDs)"
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		id, ok := item.(string)
		if !ok || id == "" {
			return "every entry must be a non-empty record ID"
		}
		if seen[id] {
			return "must not repeat an entry"
		}
		seen[id] = true
	}
	return ""
}

// checkEntry checks one group entry: an object whose keys are declared fields, with the
// required ones present and each value of its field's type.
func checkEntry(f Field, v any) string {
	if found := entryProblems(f, v); len(found) > 0 {
		return found[0].msg
	}
	return ""
}

// entryProblems checks one entry: no unknown keys, and every field in the written order.
func entryProblems(f Field, v any) []entryProblem {
	m, ok := v.(map[string]any)
	if !ok {
		return []entryProblem{{msg: "expected an entry (an object)"}}
	}
	var found []entryProblem
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if _, ok := f.Fields[k]; !ok {
			found = append(found, entryProblem{msg: "has unknown field " + k})
		}
	}
	for _, name := range f.FieldNames() {
		sf := f.Fields[name]
		sv, present := m[name]
		if !present || sv == nil || sv == "" {
			if sf.Required {
				found = append(found, entryProblem{name, fmt.Sprintf("field %s is required", name)})
			}
			continue
		}
		if msg := checkValue(sf, sv); msg != "" {
			found = append(found, entryProblem{name, fmt.Sprintf("field %s %s", name, msg)})
		}
	}
	return found
}

// checkEntryFields checks the fields declared under a group or a block: one level, scalar
// types only, no lists or references. The key "type" is reserved for the block choice.
func checkEntryFields(model *Model, cname, fname string, fields map[string]Field) error {
	if _, ok := fields["type"]; ok {
		return fmt.Errorf("collection %s field %s: type is a reserved key", cname, fname)
	}
	for sname, sf := range fields {
		if sf.ReadOnly {
			return fmt.Errorf("collection %s field %s.%s: only a top-level field can be read_only", cname, fname, sname)
		}
		if sf.Default != nil {
			return fmt.Errorf("collection %s field %s.%s: only a top-level field has a default", cname, fname, sname)
		}
		if sf.Accept != nil && !sf.IsMediaRef() {
			return checkAccept(cname, fname+"."+sname, sf)
		}
		if err := checkDefaults(cname, fname+"."+sname, sf); err != nil {
			return err
		}
		if sf.Tab != "" {
			return fmt.Errorf("collection %s field %s.%s: only a top-level field has a tab", cname, fname, sname)
		}
		if sf.Section != "" {
			return fmt.Errorf("collection %s field %s.%s: only a top-level field has a section", cname, fname, sname)
		}
		if sf.MaxDepth != 0 {
			return fmt.Errorf("collection %s field %s.%s: max_depth applies only to menu", cname, fname, sname)
		}
		switch sf.Type {
		case Text, Textarea, RichText, Number, Integer, Email, URL, Boolean, Date, Datetime, Video:
		case Select:
			if len(sf.Options) == 0 {
				return fmt.Errorf("collection %s field %s.%s: select needs options", cname, fname, sname)
			}
		case Relation, Image, File, Table:
			// References follow the rules of a top-level field (ADR 0060).
			if err := checkField(model, cname, Collection{}, fname+"."+sname, sf); err != nil {
				return err
			}
		default:
			return fmt.Errorf("collection %s field %s.%s: %s is not allowed inside a group", cname, fname, sname, sf.Type)
		}
		reference := sf.Type == Relation || sf.IsMediaRef()
		if sf.Repeatable || sf.MaxItems != 0 && !sf.takesSeveral() || sf.From != "" || !reference && (sf.Multiple || len(sf.To) > 0 || sf.Filter != nil) {
			return fmt.Errorf("collection %s field %s.%s: list and reference options are not allowed inside a group", cname, fname, sname)
		}
	}
	return nil
}

// checkBlock checks one entry of a blocks field: its "type" names a block, and the rest of
// the entry follows that block's fields.
func checkBlock(f Field, v any) string {
	if found := blockProblems(f, v); len(found) > 0 {
		return found[0].msg
	}
	return ""
}

// blockProblems checks one block entry against the block its type names.
func blockProblems(f Field, v any) []entryProblem {
	m, ok := v.(map[string]any)
	if !ok {
		return []entryProblem{{msg: "expected an entry (an object)"}}
	}
	t, _ := m["type"].(string)
	b, ok := f.Blocks[t]
	if !ok {
		return []entryProblem{{msg: "has no known block type"}}
	}
	rest := maps.Clone(m)
	delete(rest, "type")
	return entryProblems(b, rest)
}

// checkLabel checks a collection's label: a field name, or a pattern whose {field} placeholders
// all name labelable fields. Labelable fields are text-like, number, date, datetime and select.
func checkLabel(cname string, c Collection) error {
	labelable := map[FieldType]bool{Text: true, Textarea: true, Slug: true, Number: true, Integer: true, Email: true, URL: true, Date: true, Datetime: true, Select: true}
	var refs []string
	if !strings.Contains(c.Label, "{") {
		refs = []string{c.Label}
	} else {
		rest := c.Label
		for {
			open := strings.IndexByte(rest, '{')
			if open < 0 {
				break
			}
			end := strings.IndexByte(rest[open:], '}')
			if end < 0 {
				return fmt.Errorf("collection %s: label has an unclosed placeholder", cname)
			}
			refs = append(refs, rest[open+1:open+end])
			rest = rest[open+end+1:]
		}
		if strings.Contains(rest, "}") {
			return fmt.Errorf("collection %s: label has a stray }", cname)
		}
	}
	for _, name := range refs {
		f, ok := c.Fields[name]
		if !ok {
			return fmt.Errorf("collection %s: label names unknown field %q", cname, name)
		}
		if !labelable[f.Type] || f.Multiple {
			return fmt.Errorf("collection %s: label field %q of type %s cannot be shown", cname, name, f.Type)
		}
	}
	return nil
}

// checkRelationFilter checks a relation's filter against the target collection (ADR 0024): each
// key is a filterable field of the target and each value has the field's type. Numbers are kept as
// float64 so they compare equal to stored values.
func checkRelationFilter(cname, fname, to string, target Collection, filter map[string]any) error {
	for name, want := range filter {
		tf, ok := target.Fields[name]
		if !ok {
			return fmt.Errorf("collection %s field %s: filter names %q, which %s does not have", cname, fname, name, to)
		}
		bad := fmt.Errorf("collection %s field %s: filter %q expects a value of type %s", cname, fname, name, tf.Type)
		switch tf.Type {
		case Text, Textarea, Slug, Email, URL, Date, Datetime:
			if _, ok := want.(string); !ok {
				return bad
			}
		case Select:
			if s, ok := want.(string); !ok || !tf.Options.Has(s) {
				return fmt.Errorf("collection %s field %s: filter %q must be one of the options of %s", cname, fname, name, to)
			}
		case Number, Integer:
			n, ok := asFloat(want)
			if !ok {
				return bad
			}
			filter[name] = n
		case Boolean:
			if _, ok := want.(bool); !ok {
				return bad
			}
		default:
			return fmt.Errorf("collection %s field %s: filter cannot use %s field %q", cname, fname, tf.Type, name)
		}
	}
	return nil
}

// asFloat reads a YAML number of any integer or float kind.
func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// MatchesFilter reports whether a stored record meets every equality condition of a relation's
// filter (ADR 0024). An absent field never matches.
func MatchesFilter(data, filter map[string]any) bool {
	for name, want := range filter {
		got, ok := data[name]
		if !ok || got != want {
			return false
		}
	}
	return true
}

// checkVideo checks a stored video; maps live in rich text only.
func checkVideo(v any) string {
	value, ok := v.(map[string]any)
	if !ok {
		return "expected a YouTube or Vimeo video link"
	}
	video, err := embed.FromValue(value)
	if err != nil || video.IsMap() {
		return "expected a YouTube or Vimeo video"
	}
	return ""
}
