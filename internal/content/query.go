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

// ListQuery selects, orders and pages the records of one collection through one access pattern
// (ADR 0052). The pattern gives the filter fields, the sort and the direction; the caller gives only
// the values of the pattern's filter fields.
type ListQuery struct {
	// Pattern names the access pattern. Required. "all" is every collection's implicit pattern.
	Pattern string
	// Equal gives the value of each field the pattern filters on, written as text as it arrives
	// from a URL. It must name exactly those fields.
	Equal map[string]string
	// OwnedBy keeps only records created by this user. Empty keeps every record.
	OwnedBy string
	// Limit is the page size. Zero means the collection's default page size.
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

// ListPage returns one page of a collection through an access pattern. With publicOnly set, only
// published records are considered. The pattern is checked first, so an undeclared read is refused
// before any record is loaded. The matching and paging still run over the records from the
// repository; a backend that can answer the pattern from an index moves that work into the repository.
func (s *Service) ListPage(ctx context.Context, typ string, publicOnly bool, q ListQuery) (Page, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Page{}, err
	}
	plan, err := planList(coll, q)
	if err != nil {
		return Page{}, err
	}
	if pr, ok := s.repo.(PatternRepository); ok {
		var rows []Record
		rows, err = pr.ListMatching(ctx, typ, plan.match(publicOnly))
		if err != nil {
			return Page{}, err
		}
		page := plan.cut(rows)
		if publicOnly {
			for i := range page.Items {
				page.Items[i] = page.Items[i].public()
			}
		}
		return page, nil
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

// PatternOf returns the access pattern a list of a type would use, so a caller can check who may see
// its fields before the read runs. An unknown pattern is a QueryError.
func (s *Service) PatternOf(typ, name string) (schema.AccessPattern, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return schema.AccessPattern{}, err
	}
	if name == "" {
		return schema.AccessPattern{}, &QueryError{Errors: []schema.FieldError{{Field: "pattern", Message: "is required"}}}
	}
	pat, ok := coll.Pattern(name)
	if !ok {
		return schema.AccessPattern{}, &QueryError{Errors: []schema.FieldError{{Field: "pattern", Message: "is not declared for this type"}}}
	}
	return pat, nil
}

// listPlan is a validated list query: the pattern's typed filter, sort and direction, and the paging position.
type listPlan struct {
	limit     int
	sortField string
	desc      bool
	ownedBy   string
	filter    map[string]any
	after     *Record
}

// planList validates a query against the pattern it names and turns it into typed values. Every
// problem is reported together, as a QueryError.
func planList(coll schema.Collection, q ListQuery) (listPlan, error) {
	var problems []schema.FieldError
	if q.Pattern == "" {
		problems = append(problems, schema.FieldError{Field: "pattern", Message: "is required"})
		return listPlan{}, &QueryError{Errors: problems}
	}
	pat, ok := coll.Pattern(q.Pattern)
	if !ok {
		problems = append(problems, schema.FieldError{Field: "pattern", Message: "is not declared for this type"})
		return listPlan{}, &QueryError{Errors: problems}
	}
	problems = checkEqual(pat, q.Equal, problems)
	list := coll.EffectiveList()
	p := listPlan{ownedBy: q.OwnedBy, sortField: pat.Sort, desc: pat.Direction == "desc", limit: q.Limit}
	if p.sortField == "" {
		p.sortField = "id"
	}
	if p.limit == 0 {
		p.limit = list.PageSize
	}
	if p.limit < 1 || p.limit > list.MaxPageSize {
		problems = append(problems, schema.FieldError{Field: "limit", Message: fmt.Sprintf("must be from 1 to %d", list.MaxPageSize)})
	}
	equal := map[string]string{}
	for _, name := range pat.Equal {
		equal[name] = q.Equal[name]
	}
	p.filter, problems = typedFilter(coll, equal, problems)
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

// checkEqual requires exactly the pattern's filter fields: each must be given, and no other field may be.
func checkEqual(pat schema.AccessPattern, given map[string]string, problems []schema.FieldError) []schema.FieldError {
	names := make([]string, 0, len(given))
	for name := range given {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !slices.Contains(pat.Equal, name) {
			problems = append(problems, schema.FieldError{Field: name, Message: "is not a filter field of pattern " + pat.Name})
		}
	}
	for _, name := range pat.Equal {
		if given[name] == "" {
			problems = append(problems, schema.FieldError{Field: name, Message: "is required by pattern " + pat.Name})
		}
	}
	return problems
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
			problems = append(problems, schema.FieldError{Field: name, Message: msg})
			continue
		}
		typed[name] = v
	}
	return typed, problems
}

// keeps says whether a record is in the listing: published for the public, owned for an own
// scope, and matching every filter.
func (p listPlan) keeps(rec Record, publicOnly bool) bool {
	if rec.DeletedAt != nil || (publicOnly && !rec.Published) {
		return false
	}
	if p.ownedBy != "" && rec.CreatedBy != p.ownedBy {
		return false
	}
	return matchesFilter(rec, p.filter)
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
