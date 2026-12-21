package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// parseListQuery reads limit, sort, cursor and filter[field] from a list request. A bad
// parameter is reported as a field problem, the same shape as a bad record.
func parseListQuery(r *http.Request) (content.ListQuery, []fieldProblem) {
	var q content.ListQuery
	var problems []fieldProblem
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return q, []fieldProblem{{Field: "query", Message: "is not a valid query string"}}
	}
	if values.Has("limit") {
		n, err := strconv.Atoi(values.Get("limit"))
		if err != nil || n < 1 || n > content.MaxLimit {
			problems = append(problems, fieldProblem{Field: "limit", Message: fmt.Sprintf("must be from 1 to %d", content.MaxLimit)})
		} else {
			q.Limit = n
		}
	}
	if s := values.Get("sort"); s != "" {
		name, desc := strings.CutPrefix(s, "-")
		if name == "" {
			problems = append(problems, fieldProblem{Field: "sort", Message: "is not a field of this type"})
		}
		q.Sort, q.Desc = name, desc
	}
	q.Cursor = values.Get("cursor")
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys) // a fixed order keeps the problem list stable
	for _, key := range keys {
		vals := values[key]
		rest, ok := strings.CutPrefix(key, "filter[")
		if !ok {
			continue
		}
		name, ok := strings.CutSuffix(rest, "]")
		if !ok || name == "" {
			problems = append(problems, fieldProblem{Field: key, Message: "is not a valid filter"})
			continue
		}
		if q.Filter == nil {
			q.Filter = map[string]string{}
		}
		q.Filter[name] = vals[0]
	}
	return q, problems
}
