package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
)

// problemNamespace prefixes every problem type (ADR 0023). A URN keeps the type stable without
// owning a domain.
const problemNamespace = "urn:umlaut:problem:"

// problemKind is one problem type: the slug after the namespace and its fixed title.
type problemKind struct {
	Slug  string
	Title string
}

// kindByStatus maps an HTTP status to its problem type. A status not listed here is an internal
// error, so no response goes out without a type.
var kindByStatus = map[int]problemKind{
	http.StatusBadRequest:           {"invalid-request", "Invalid request"},
	http.StatusUnauthorized:         {"unauthorised", "Unauthorised"},
	http.StatusForbidden:            {"forbidden", "Forbidden"},
	http.StatusNotFound:             {"not-found", "Not found"},
	http.StatusConflict:             {"conflict", "Conflict"},
	http.StatusPreconditionFailed:   {"precondition-failed", "Precondition failed"},
	http.StatusUnsupportedMediaType: {"invalid-request", "Invalid request"},
	http.StatusTooManyRequests:      {"rate-limited", "Too many requests"},
	http.StatusInternalServerError:  {"internal-error", "Internal error"},
}

var (
	kindInvalidRecord = problemKind{"invalid-record", "Invalid record"}
	kindInvalidQuery  = problemKind{"invalid-query", "Invalid query"}
)

// writeError answers with an RFC 9457 problem for the status. detail explains this request.
func writeError(w http.ResponseWriter, status int, detail string) {
	kind, ok := kindByStatus[status]
	if !ok {
		kind = kindByStatus[http.StatusInternalServerError]
	}
	writeProblem(w, status, kind, detail, nil)
}

// writeProblems answers 400 with a validation problem and one entry per field. The status stays
// 400: moving it to 422 would change the contract inside v1 (ADR 0022).
func writeProblems(w http.ResponseWriter, problems []fieldProblem) {
	kind, detail := kindInvalidRecord, "invalid record"
	if len(problems) > 0 && (problems[0].Field == "limit" || problems[0].Field == "sort" ||
		problems[0].Field == "query" || problems[0].Field == "cursor" || strings.HasPrefix(problems[0].Field, "filter[")) {
		kind, detail = kindInvalidQuery, "invalid query"
	}
	writeProblem(w, http.StatusBadRequest, kind, detail, problems)
}

// writeProblem writes the problem body. During the migration window (ADR 0023) it also keeps the
// older error and fields members, so existing clients still read their message.
func writeProblem(w http.ResponseWriter, status int, kind problemKind, detail string, fields []fieldProblem) {
	body := map[string]any{
		"type":   problemNamespace + kind.Slug,
		"title":  kind.Title,
		"status": status,
		"detail": detail,
		"error":  detail,
	}
	if fields != nil {
		body["errors"] = fields
		body["fields"] = fields
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
