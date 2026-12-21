package content

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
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
	var problems []schema.FieldError
	if q.Limit == 0 {
		q.Limit = DefaultLimit
	}
	if q.Limit < 1 || q.Limit > MaxLimit {
		problems = append(problems, schema.FieldError{Field: "limit", Message: fmt.Sprintf("must be from 1 to %d", MaxLimit)})
	}
	sortField := q.Sort
	if sortField == "" {
		sortField = "id"
	}
	if sortField != "id" {
		if _, ok := coll.Fields[sortField]; !ok {
			problems = append(problems, schema.FieldError{Field: "sort", Message: "is not a field of this type"})
		}
	}
	typed := make(map[string]any, len(q.Filter))
	names := make([]string, 0, len(q.Filter))
	for name := range q.Filter {
		names = append(names, name)
	}
	sort.Strings(names) // a fixed order keeps the problem list stable
	for _, name := range names {
		v, msg := coll.ParseFilter(name, q.Filter[name])
		if msg != "" {
			problems = append(problems, schema.FieldError{Field: "filter[" + name + "]", Message: msg})
			continue
		}
		typed[name] = v
	}
	var after *Record
	if q.Cursor != "" {
		key, derr := decodeCursor(q.Cursor)
		if derr != nil {
			problems = append(problems, schema.FieldError{Field: "cursor", Message: "is not valid"})
		} else {
			after = &Record{ID: key.ID, Data: map[string]any{sortField: key.V}}
		}
	}
	if len(problems) > 0 {
		return Page{}, &QueryError{Errors: problems}
	}

	all, err := s.repo.List(ctx, typ)
	if err != nil {
		return Page{}, err
	}
	matched := make([]Record, 0, len(all))
	for _, rec := range all {
		if publicOnly && !rec.Published {
			continue
		}
		if q.OwnedBy != "" && rec.CreatedBy != q.OwnedBy {
			continue
		}
		if matchesFilter(rec, typed) {
			matched = append(matched, rec)
		}
	}
	less := func(a, b Record) bool {
		c := compareValues(sortKey(a, sortField), sortKey(b, sortField))
		if c == 0 {
			c = compareValues(a.ID, b.ID)
		}
		if q.Desc {
			return c > 0
		}
		return c < 0
	}
	sort.SliceStable(matched, func(i, j int) bool { return less(matched[i], matched[j]) })

	start := 0
	if after != nil {
		for start < len(matched) && !less(*after, matched[start]) {
			start++
		}
	}
	end := start + q.Limit
	if end > len(matched) {
		end = len(matched)
	}
	items := matched[start:end]
	page := Page{Items: items}
	if end < len(matched) && len(items) > 0 {
		last := items[len(items)-1]
		page.NextCursor = encodeCursor(sortKey(last, sortField), last.ID)
	}
	return page, nil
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
