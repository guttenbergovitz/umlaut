package content

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// DefaultLimit and MaxLimit bound the size of one page.
const (
	DefaultLimit = 50
	MaxLimit     = 100
)

// ListQuery selects, orders and pages the records of one collection.
type ListQuery struct {
	// Filter keeps records whose fields equal the given values, written as text as they
	// arrive from a URL. Each value is read as the type of its field.
	Filter map[string]string
	// Search keeps records with the text somewhere in SearchFields, ignoring case. Empty keeps all.
	Search string
	// SearchFields names the text fields Search reads. Nil means every text field of the type. A
	// caller passes only the fields the viewer may see, so a search cannot reveal a hidden value.
	SearchFields []string
	// Sort names the field to order by. Empty orders by ID.
	Sort string
	// Desc reverses the order.
	Desc bool
	// OwnedBy keeps only records created by this user. Empty keeps every record.
	OwnedBy string
	// Limit is the page size. Zero means DefaultLimit.
	Limit int
	// Cursor is the NextCursor of the previous page, or empty for the first page.
	Cursor string
}

// Page is one page of records. NextCursor is empty on the last page.
type Page struct {
	Items      []Record
	NextCursor string
}

// QueryError lists every problem with a list query that was refused.
type QueryError struct {
	Errors []schema.FieldError
}

func (e *QueryError) Error() string {
	parts := make([]string, 0, len(e.Errors))
	for _, fe := range e.Errors {
		parts = append(parts, fe.Error())
	}
	return "invalid query: " + strings.Join(parts, "; ")
}

// cursorKey is the position of the last record on a page: its sort value and its ID.
type cursorKey struct {
	V  any    `json:"v"`
	ID string `json:"id"`
}

// ListPage returns one page of a collection. With publicOnly set, only published records
// are considered. The filter, sort and paging run over the records from the repository:
// the proof of concept keeps them in memory. Move them into the repository when a backend
// needs it.
func (s *Service) ListPage(ctx context.Context, typ string, publicOnly bool, q ListQuery) (Page, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Page{}, err
	}
	plan, err := planList(coll, q)
	if err != nil {
		return Page{}, err
	}
	all, err := s.repo.List(ctx, typ)
	if err != nil {
		return Page{}, err
	}
	matched := make([]Record, 0, len(all))
	for _, rec := range all {
		if plan.keeps(rec, publicOnly) {
			matched = append(matched, rec)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool { return plan.less(matched[i], matched[j]) })
	page := plan.page(matched)
	if publicOnly {
		for i := range page.Items {
			page.Items[i] = page.Items[i].public()
		}
	}
	return page, nil
}

// listPlan is a validated list query: the typed filter, the sort field and the paging position.
type listPlan struct {
	limit        int
	sortField    string
	desc         bool
	ownedBy      string
	filter       map[string]any
	search       string
	searchFields []string
	after        *Record
}

// planList validates a query and turns its parameters into typed values. Every problem is
// reported together, as a QueryError.
func planList(coll schema.Collection, q ListQuery) (listPlan, error) {
	var problems []schema.FieldError
	p := listPlan{limit: q.Limit, desc: q.Desc, ownedBy: q.OwnedBy, sortField: q.Sort}
	if p.limit == 0 {
		p.limit = DefaultLimit
	}
	if p.limit < 1 || p.limit > MaxLimit {
		problems = append(problems, schema.FieldError{Field: "limit", Message: fmt.Sprintf("must be from 1 to %d", MaxLimit)})
	}
	if p.sortField == "" {
		p.sortField = "id"
	}
	if _, ok := coll.Fields[p.sortField]; !ok && p.sortField != "id" {
		problems = append(problems, schema.FieldError{Field: "sort", Message: "is not a field of this type"})
	}
	p.filter, problems = typedFilter(coll, q.Filter, problems)
	p.search = strings.ToLower(strings.TrimSpace(q.Search))
	p.searchFields = q.SearchFields
	if p.searchFields == nil {
		for name, f := range coll.Fields {
			if isTextType(f.Type) {
				p.searchFields = append(p.searchFields, name)
			}
		}
		slices.Sort(p.searchFields)
	}
	for _, name := range p.searchFields {
		if f, ok := coll.Fields[name]; !ok || !isTextType(f.Type) {
			problems = append(problems, schema.FieldError{Field: "search", Message: "names " + name + ", which is not a text field of this type"})
		}
	}
	if q.Cursor != "" {
		key, err := decodeCursor(q.Cursor)
		if err != nil {
			problems = append(problems, schema.FieldError{Field: "cursor", Message: "is not valid"})
		} else {
			p.after = &Record{ID: key.ID, Data: map[string]any{p.sortField: key.V}}
		}
	}
	if len(problems) > 0 {
		return listPlan{}, &QueryError{Errors: problems}
	}
	return p, nil
}

// typedFilter reads each filter value as the type of its field. The names are visited in order so
// the problem list is stable.
func typedFilter(coll schema.Collection, raw map[string]string, problems []schema.FieldError) (map[string]any, []schema.FieldError) {
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
	typed := make(map[string]any, len(raw))
	for _, name := range names {
		v, msg := coll.ParseFilter(name, raw[name])
		if msg != "" {
			problems = append(problems, schema.FieldError{Field: "filter[" + name + "]", Message: msg})
			continue
		}
		typed[name] = v
	}
	return typed, problems
}

// keeps says whether a record is in the listing: published for the public, owned for an own
// scope, and matching every filter.
func (p listPlan) keeps(rec Record, publicOnly bool) bool {
	if publicOnly && !rec.Published {
		return false
	}
	if p.ownedBy != "" && rec.CreatedBy != p.ownedBy {
		return false
	}
	if p.search != "" && !p.matchesSearch(rec) {
		return false
	}
	return matchesFilter(rec, p.filter)
}

// matchesSearch says whether one of the search fields of rec holds the search text.
func (p listPlan) matchesSearch(rec Record) bool {
	for _, name := range p.searchFields {
		if s, ok := rec.Data[name].(string); ok && strings.Contains(strings.ToLower(s), p.search) {
			return true
		}
	}
	return false
}

// isTextType says whether a field holds text that search can read.
func isTextType(t schema.FieldType) bool {
	return t == schema.Text || t == schema.Textarea || t == schema.Slug
}

// less orders records by the sort field, then by ID, in the plan's direction.
func (p listPlan) less(a, b Record) bool {
	c := compareValues(sortKey(a, p.sortField), sortKey(b, p.sortField))
	if c == 0 {
		c = compareValues(a.ID, b.ID)
	}
	if p.desc {
		return c > 0
	}
	return c < 0
}

// page cuts one page from the ordered records, starting after the cursor position, and sets the
// cursor for the next page when more records follow.
func (p listPlan) page(ordered []Record) Page {
	start := 0
	if p.after != nil {
		for start < len(ordered) && !p.less(*p.after, ordered[start]) {
			start++
		}
	}
	end := min(start+p.limit, len(ordered))
	items := ordered[start:end]
	out := Page{Items: items}
	if end < len(ordered) && len(items) > 0 {
		last := items[len(items)-1]
		out.NextCursor = encodeCursor(sortKey(last, p.sortField), last.ID)
	}
	return out
}

func sortKey(rec Record, field string) any {
	if field == "id" {
		return rec.ID
	}
	return rec.Data[field]
}

func matchesFilter(rec Record, filter map[string]any) bool {
	for name, want := range filter {
		if compareValues(rec.Data[name], want) != 0 {
			return false
		}
	}
	return true
}

// compareValues orders values of the kinds a record can hold. nil sorts first, then
// booleans, numbers, strings, and anything else by its text.
func compareValues(a, b any) int {
	ra, rb := rank(a), rank(b)
	if ra != rb {
		return ra - rb
	}
	switch x := a.(type) {
	case nil:
		return 0
	case bool:
		y := b.(bool)
		switch {
		case x == y:
			return 0
		case !x:
			return -1
		default:
			return 1
		}
	case float64:
		y := b.(float64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		default:
			return 0
		}
	case string:
		return strings.Compare(x, b.(string))
	default:
		return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
	}
}

func rank(v any) int {
	switch v.(type) {
	case nil:
		return 0
	case bool:
		return 1
	case float64:
		return 2
	case string:
		return 3
	default:
		return 4
	}
}

func encodeCursor(v any, id string) string {
	raw, _ := json.Marshal(cursorKey{V: v, ID: id})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(s string) (cursorKey, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursorKey{}, err
	}
	var key cursorKey
	if err := json.Unmarshal(raw, &key); err != nil {
		return cursorKey{}, err
	}
	return key, nil
}
