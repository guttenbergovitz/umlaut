package httpapi

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// listReserved are the list parameters that are not filter values. Every other parameter names a
// filter field of the chosen access pattern (ADR 0052).
var listReserved = map[string]bool{"pattern": true, "limit": true, "cursor": true}

// parseListQuery reads pattern, limit, cursor and the filter values of a list request. The pattern
// and its fields are checked against the content model, not here. A bad number is a field problem,
// the same shape as a bad record.
func parseListQuery(r *http.Request) (content.ListQuery, []fieldProblem) {
	var q content.ListQuery
	var problems []fieldProblem
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return q, []fieldProblem{{Field: "query", Message: "is not a valid query string"}}
	}
	q.Pattern = values.Get("pattern")
	if values.Has("limit") {
		n, err := strconv.Atoi(values.Get("limit"))
		if err != nil || n < 1 {
			problems = append(problems, fieldProblem{Field: "limit", Message: "must be a whole number above zero"})
		} else {
			q.Limit = n
		}
	}
	q.Cursor = values.Get("cursor")
	keys := make([]string, 0, len(values))
	for key := range values {
		if !listReserved[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys) // a fixed order keeps the problem list stable
	for _, key := range keys {
		if q.Equal == nil {
			q.Equal = map[string]string{}
		}
		q.Equal[key] = values[key][0]
	}
	return q, problems
}
