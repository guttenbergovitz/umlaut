// Package httpapi serves the content API described by contracts/api (ADR 0002).
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// maxBodyBytes caps the size of a request body.
const maxBodyBytes = 1 << 20

// NewHandler returns the API without user accounts: only the static admin token
// identifies a caller. See NewHandlerWithIdentity.
func NewHandler(svc *content.Service, adminToken string) http.Handler {
	return NewHandlerWithIdentity(svc, nil, adminToken)
}

// NewHandlerWithIdentity returns the API. Reads are public and show only published
// records. A bearer credential is either a personal token of a user (ADR 0012) or the
// static admin token, which is kept as a bridge until users exist. Every write and
// every draft read checks the caller's permission. A presented credential that is
// neither is refused with 401, even on public reads.
func NewHandlerWithIdentity(svc *content.Service, ids *identity.Service, adminToken string, opts ...Option) http.Handler {
	h := &handler{
		svc: svc, ids: ids, adminToken: adminToken,
		limiter: identity.NewLimiter(loginMaxFailures, loginWindow, time.Now),
	}
	for _, o := range opts {
		o(h)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/{type}", h.list)
	mux.HandleFunc("POST /api/v1/{type}", h.create)
	mux.HandleFunc("GET /api/v1/{type}/{id}", h.get)
	mux.HandleFunc("PUT /api/v1/{type}/{id}", h.update)
	mux.HandleFunc("POST /api/v1/auth/token", h.issueToken)
	mux.HandleFunc("POST /api/v1/{type}/{id}/publish", h.publish)
	mux.HandleFunc("POST /api/v1/{type}/{id}/unpublish", h.unpublish)
	mux.HandleFunc("POST /api/v1/{type}/{id}/discard", h.discard)
	mux.HandleFunc("GET /api/v1/{type}/{id}/revisions", h.revisions)
	mux.HandleFunc("POST /api/v1/{type}/{id}/revisions/{seq}/restore", h.restore)
	return mux
}

// Sign-in limits, as in the reference product: 10 failures per 15 minutes per address
// and per login (ADR 0087).
const (
	loginMaxFailures = 10
	loginWindow      = 15 * time.Minute
)

// Option configures the handler.
type Option func(*handler)

// TrustedProxies names the proxies whose forwarded client address is believed.
func TrustedProxies(addrs ...netip.Addr) Option {
	return func(h *handler) { h.trusted = append(h.trusted, addrs...) }
}

type handler struct {
	svc        *content.Service
	ids        *identity.Service
	adminToken string
	limiter    *identity.Limiter
	trusted    []netip.Addr
}

// caller is who sent the request. The zero value is an anonymous public caller.
type caller struct {
	user          identity.User
	authenticated bool
	static        bool // the static admin token, which has every right
}

// resolve identifies the caller. It returns false when a credential was presented and
// it is not valid.
func (h *handler) resolve(r *http.Request) (caller, bool) {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return caller{}, true
	}
	if h.adminToken != "" && subtle.ConstantTimeCompare([]byte(raw), []byte(h.adminToken)) == 1 {
		return caller{authenticated: true, static: true}, true
	}
	if h.ids != nil {
		if u, err := h.ids.Authenticate(r.Context(), raw); err == nil {
			return caller{user: u, authenticated: true}, true
		}
	}
	return caller{}, false
}

// allow writes 401 for no or bad credentials, 403 when the caller's scope for this action
// on this type is not all, and reports whether the request may go on. An own scope is
// refused until records carry an owner.
func (h *handler) allow(w http.ResponseWriter, r *http.Request, typ string, act identity.Action) bool {
	c, ok := h.resolve(r)
	if !ok || !c.authenticated {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return false
	}
	if c.static {
		return true
	}
	scope, err := h.ids.Scope(r.Context(), c.user, typ, act)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return false
	}
	if scope != identity.ScopeAll {
		writeError(w, http.StatusForbidden, "forbidden")
		return false
	}
	return true
}

// readerView reports whether the caller sees only published records of a type. Reading
// drafts needs a read scope of all; anonymous callers see published records only (as in
// the reference). It writes 401 for a bad credential and 500 when permissions cannot be read.
func (h *handler) readerView(w http.ResponseWriter, r *http.Request, typ string) (publishedOnly bool, ok bool) {
	c, valid := h.resolve(r)
	if !valid {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return false, false
	}
	if c.static {
		return false, true
	}
	if !c.authenticated {
		return true, true
	}
	scope, err := h.ids.Scope(r.Context(), c.user, typ, identity.ActionRead)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return false, false
	}
	return scope != identity.ScopeAll, true
}

type recordJSON struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Published bool           `json:"published"`
	Data      map[string]any `json:"data"`
}

type fieldProblem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// issueToken exchanges a login and password for a personal API token. The token is in the
// response once; only its digest is stored. Every failure gives the same answer (ADR 0012).
func (h *handler) issueToken(w http.ResponseWriter, r *http.Request) {
	if h.ids == nil {
		writeError(w, http.StatusUnauthorized, "invalid login or password")
		return
	}
	var body struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	ipKey := "ip:" + clientIP(r, h.trusted)
	userKey := "user:" + strings.ToLower(strings.TrimSpace(body.Login))
	if retry, blocked := h.limiter.Blocked(ipKey, userKey); blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Max(1, math.Ceil(retry.Seconds())))))
		writeError(w, http.StatusTooManyRequests, "too many failed sign-in attempts; wait and try again")
		return
	}
	u, err := h.ids.SignIn(r.Context(), body.Login, body.Password)
	if err != nil {
		h.limiter.RecordFailure(ipKey, userKey)
		writeError(w, http.StatusUnauthorized, "invalid login or password")
		return
	}
	h.limiter.Clear(userKey)
	plain, err := h.ids.IssueToken(r.Context(), u)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue a token")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": plain, "login": u.Login, "role": u.Role})
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	q, problems := parseListQuery(r)
	if len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	publishedOnly, ok := h.readerView(w, r, r.PathValue("type"))
	if !ok {
		return
	}
	page, err := h.svc.ListPage(r.Context(), r.PathValue("type"), publishedOnly, q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]recordJSON, 0, len(page.Items))
	for _, rec := range page.Items {
		out = append(out, toJSON(rec))
	}
	var next any // null on the last page
	if page.NextCursor != "" {
		next = page.NextCursor
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": next})
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	publishedOnly, ok := h.readerView(w, r, r.PathValue("type"))
	if !ok {
		return
	}
	rec, err := h.svc.Get(r.Context(), r.PathValue("type"), r.PathValue("id"), publishedOnly)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, r.PathValue("type"), identity.ActionCreate) {
		return
	}
	var data map[string]any
	if err := decodeBody(w, r, &data); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	rec, err := h.svc.Create(r.Context(), r.PathValue("type"), data)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toJSON(rec))
}

func (h *handler) publish(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, r.PathValue("type"), identity.ActionPublish) {
		return
	}
	rec, err := h.svc.Publish(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, r.PathValue("type"), identity.ActionUpdate) {
		return
	}
	var data map[string]any
	if err := decodeBody(w, r, &data); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	rec, err := h.svc.Update(r.Context(), r.PathValue("type"), r.PathValue("id"), data)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) unpublish(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, r.PathValue("type"), identity.ActionPublish) {
		return
	}
	rec, err := h.svc.Unpublish(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) discard(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, r.PathValue("type"), identity.ActionUpdate) {
		return
	}
	rec, err := h.svc.Discard(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

// revisionJSON is one entry of a record's history (ADR 0011).
type revisionJSON struct {
	Seq         int            `json:"seq"`
	Published   bool           `json:"published"`
	Publication bool           `json:"publication"`
	CreatedAt   string         `json:"created_at"`
	Data        map[string]any `json:"data"`
}

func (h *handler) revisions(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, r.PathValue("type"), identity.ActionRead) {
		return
	}
	revs, err := h.svc.Revisions(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]revisionJSON, 0, len(revs))
	for _, rv := range revs {
		out = append(out, revisionJSON{
			Seq: rv.Seq, Published: rv.Published, Publication: rv.Publication,
			CreatedAt: rv.CreatedAt.Format(time.RFC3339Nano), Data: rv.Data,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *handler) restore(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, r.PathValue("type"), identity.ActionUpdate) {
		return
	}
	seq, err := strconv.Atoi(r.PathValue("seq"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	rec, err := h.svc.Restore(r.Context(), r.PathValue("type"), r.PathValue("id"), seq)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	return json.NewDecoder(r.Body).Decode(v)
}

func toJSON(rec content.Record) recordJSON {
	return recordJSON{ID: rec.ID, Type: rec.Type, Published: rec.Published, Data: rec.Data}
}

func writeServiceError(w http.ResponseWriter, err error) {
	var verr *content.ValidationError
	var qerr *content.QueryError
	switch {
	case errors.As(err, &verr):
		writeProblems(w, toProblems(verr.Errors))
	case errors.As(err, &qerr):
		writeProblems(w, toProblems(qerr.Errors))
	case errors.Is(err, content.ErrUnknownType):
		writeError(w, http.StatusNotFound, "unknown content type")
	case errors.Is(err, content.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, content.ErrNoPublishedRevision):
		writeError(w, http.StatusConflict, content.ErrNoPublishedRevision.Error())
	default:
		// The cause is not sent to the caller; it may name internal details.
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func toProblems(errs []schema.FieldError) []fieldProblem {
	out := make([]fieldProblem, 0, len(errs))
	for _, fe := range errs {
		out = append(out, fieldProblem(fe))
	}
	return out
}

// writeProblems answers 400 with each problem with a field. The error names the kind of
// problem: a list query or a record.
func writeProblems(w http.ResponseWriter, problems []fieldProblem) {
	msg := "invalid record"
	if len(problems) > 0 && (problems[0].Field == "limit" || problems[0].Field == "sort" ||
		problems[0].Field == "query" || strings.HasPrefix(problems[0].Field, "filter[") || problems[0].Field == "cursor") {
		msg = "invalid query"
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg, "fields": problems})
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
