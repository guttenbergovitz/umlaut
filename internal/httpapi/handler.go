// Package httpapi serves the content API described by contracts/api (ADR 0002).
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"reflect"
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
	mux.HandleFunc("GET /api/v1/{type}/singleton", h.singleton)
	mux.HandleFunc("GET /api/v1/{type}/{id}", h.get)
	mux.HandleFunc("DELETE /api/v1/{type}/{id}", h.deleteRecord)
	mux.HandleFunc("PUT /api/v1/{type}/{id}", h.update)
	mux.HandleFunc("POST /api/v1/auth/token", h.issueToken)
	mux.HandleFunc("POST /api/v1/{type}/{id}/publish", h.publish)
	mux.HandleFunc("POST /api/v1/{type}/{id}/unpublish", h.unpublish)
	mux.HandleFunc("POST /api/v1/{type}/{id}/discard", h.discard)
	mux.HandleFunc("GET /api/v1/{type}/{id}/revisions", h.revisions)
	mux.HandleFunc("POST /api/v1/{type}/{id}/revisions/{seq}/restore", h.restore)
	mux.HandleFunc("POST /api/v1/admin/session", h.startSession)
	mux.HandleFunc("GET /api/v1/admin/session", h.currentSession)
	mux.HandleFunc("DELETE /api/v1/admin/session", h.endSession)
	mux.HandleFunc("GET /api/v1/audit", h.listAudit)
	mux.HandleFunc("GET /api/v1/users/{id}/tokens", h.listUserTokens)
	mux.HandleFunc("DELETE /api/v1/tokens/{id}", h.revokeToken)
	mux.HandleFunc("POST /api/v1/users", h.createUser)
	mux.HandleFunc("GET /api/v1/users", h.listUsers)
	mux.HandleFunc("PUT /api/v1/users/{id}/role", h.setUserRole)
	mux.HandleFunc("PUT /api/v1/users/{id}/status", h.setUserStatus)
	mux.HandleFunc("POST /api/v1/roles", h.createRole)
	mux.HandleFunc("GET /api/v1/roles", h.listRoles)
	mux.HandleFunc("DELETE /api/v1/roles/{role}", h.deleteRole)
	mux.HandleFunc("GET /api/v1/roles/{role}/types/{type}", h.roleType)
	mux.HandleFunc("PUT /api/v1/roles/{role}/types/{type}/grants/{action}", h.setGrant)
	mux.HandleFunc("PUT /api/v1/roles/{role}/types/{type}/fields/{field}", h.setFieldRule)
	return h.guard(mux)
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
		c, err := r.Cookie(sessionCookie)
		if err != nil || h.ids == nil {
			return caller{}, true
		}
		u, err := h.ids.SessionUser(r.Context(), c.Value)
		if err != nil {
			return caller{}, false
		}
		return caller{user: u, authenticated: true}, true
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

// callerScope reports what the caller may do with an action on a type. An anonymous
// caller gets scope none. It writes 401 for a bad credential and 500 when permissions
// cannot be read. The static admin token has every right and no owner.
func (h *handler) callerScope(w http.ResponseWriter, r *http.Request, typ string, act identity.Action) (c caller, scope identity.Scope, ok bool) {
	c, valid := h.resolve(r)
	if !valid {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return c, identity.ScopeNone, false
	}
	if c.static {
		return c, identity.ScopeAll, true
	}
	if !c.authenticated {
		return c, identity.ScopeNone, true
	}
	scope, err := h.ids.Scope(r.Context(), c.user, typ, act)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return c, identity.ScopeNone, false
	}
	return c, scope, true
}

// allowCreate lets the caller create a record of a type. It returns the owner to record:
// the caller, or none for the static admin token. A none scope is refused.
func (h *handler) allowCreate(w http.ResponseWriter, r *http.Request, typ string) (owner string, ok bool) {
	c, scope, ok := h.callerScope(w, r, typ, identity.ActionCreate)
	if !ok {
		return "", false
	}
	if !c.authenticated && !c.static {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return "", false
	}
	if scope == identity.ScopeNone {
		writeError(w, http.StatusForbidden, "forbidden")
		return "", false
	}
	return c.user.ID, true
}

// allowRecord lets the caller act on one existing record. An all scope allows any record;
// an own scope allows only records the caller created (ADR 0078 of the reference).
func (h *handler) allowRecord(w http.ResponseWriter, r *http.Request, typ, id string, act identity.Action) bool {
	c, scope, ok := h.callerScope(w, r, typ, act)
	if !ok {
		return false
	}
	if !c.authenticated && !c.static {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return false
	}
	switch scope {
	case identity.ScopeAll:
		return true
	case identity.ScopeOwn:
		rec, err := h.svc.Get(r.Context(), typ, id, false)
		if err != nil {
			writeServiceError(w, err)
			return false
		}
		if rec.CreatedBy != c.user.ID {
			writeError(w, http.StatusForbidden, "forbidden")
			return false
		}
		return true
	}
	writeError(w, http.StatusForbidden, "forbidden")
	return false
}

// view says what a reader may see of a type: only published records, and, for an own
// read scope, only records the reader created.
type view struct {
	publishedOnly bool
	ownedBy       string
}

// readView works out the view for a read of a type. Anonymous callers see published
// records. A signed-in caller needs a read scope: all sees everything, own sees their own
// records including drafts, none is refused.
func (h *handler) readView(w http.ResponseWriter, r *http.Request, typ string) (view, bool) {
	c, scope, ok := h.callerScope(w, r, typ, identity.ActionRead)
	if !ok {
		return view{}, false
	}
	if c.static {
		return view{}, true
	}
	if !c.authenticated {
		return view{publishedOnly: true}, true
	}
	switch scope {
	case identity.ScopeAll:
		return view{}, true
	case identity.ScopeOwn:
		return view{ownedBy: c.user.ID}, true
	}
	writeError(w, http.StatusForbidden, "forbidden")
	return view{}, false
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
	ipKey, userKey, ok := h.checkSignInLimit(w, r, body.Login)
	if !ok {
		return
	}
	u, err := h.ids.SignIn(r.Context(), body.Login, body.Password)
	if err != nil {
		h.signInFailed(r, ipKey, userKey, body.Login)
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
	v, ok := h.readView(w, r, r.PathValue("type"))
	if !ok {
		return
	}
	rules, err := h.fieldRules(r, r.PathValue("type"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	var hidden []fieldProblem
	for f := range q.Filter {
		if rules[f] == identity.FieldHidden {
			hidden = append(hidden, fieldProblem{Field: "filter[" + f + "]", Message: "is not visible to your role"})
		}
	}
	if rules[q.Sort] == identity.FieldHidden {
		hidden = append(hidden, fieldProblem{Field: "sort", Message: "is not visible to your role"})
	}
	if len(hidden) > 0 {
		writeProblems(w, hidden)
		return
	}
	q.OwnedBy = v.ownedBy
	page, err := h.svc.ListPage(r.Context(), r.PathValue("type"), v.publishedOnly, q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]recordJSON, 0, len(page.Items))
	for _, rec := range page.Items {
		out = append(out, viewJSON(rec, rules))
	}
	var next any // null on the last page
	if page.NextCursor != "" {
		next = page.NextCursor
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": next})
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	v, ok := h.readView(w, r, r.PathValue("type"))
	if !ok {
		return
	}
	rec, err := h.svc.Get(r.Context(), r.PathValue("type"), r.PathValue("id"), v.publishedOnly)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if v.ownedBy != "" && rec.CreatedBy != v.ownedBy {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	rules, err := h.fieldRules(r, r.PathValue("type"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(rec, rules))
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.allowCreate(w, r, r.PathValue("type"))
	if !ok {
		return
	}
	var data map[string]any
	if err := decodeBody(w, r, &data); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	rules, err := h.fieldRules(r, r.PathValue("type"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	for f := range data {
		if protectedField(rules, f) {
			writeError(w, http.StatusForbidden, "field "+f+" cannot be set by your role")
			return
		}
	}
	rec, err := h.svc.CreateOwned(r.Context(), r.PathValue("type"), data, owner)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toJSON(rec))
}

func (h *handler) publish(w http.ResponseWriter, r *http.Request) {
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionPublish) {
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
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionUpdate) {
		return
	}
	var data map[string]any
	if err := decodeBody(w, r, &data); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	rules, err := h.fieldRules(r, r.PathValue("type"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	if len(rules) > 0 {
		var stored content.Record
		stored, err = h.svc.Get(r.Context(), r.PathValue("type"), r.PathValue("id"), false)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		for f, rule := range rules {
			if rule != identity.FieldReadOnly && rule != identity.FieldHidden {
				continue
			}
			want, has := stored.Data[f]
			got, sent := data[f]
			switch {
			case sent && (!has || !reflect.DeepEqual(got, want)):
				writeError(w, http.StatusForbidden, "field "+f+" cannot be changed by your role")
				return
			case !sent && has:
				data[f] = want
			}
		}
	}
	rec, err := h.svc.Update(r.Context(), r.PathValue("type"), r.PathValue("id"), data)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(rec, rules))
}

func (h *handler) unpublish(w http.ResponseWriter, r *http.Request) {
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionPublish) {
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
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionUpdate) {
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
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionRead) {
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
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionUpdate) {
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

// viewJSON is toJSON without the fields the caller's role may not see (ADR 0078 of the reference).
func viewJSON(rec content.Record, rules map[string]identity.FieldRule) recordJSON {
	out := toJSON(rec)
	out.Data = make(map[string]any, len(rec.Data))
	for k, v := range rec.Data {
		if rules[k] != identity.FieldHidden {
			out.Data[k] = v
		}
	}
	return out
}

// fieldRules returns the field rules that apply to the caller on a type. The static admin
// token and anonymous callers have none.
func (h *handler) fieldRules(r *http.Request, typ string) (map[string]identity.FieldRule, error) {
	if h.ids == nil {
		return map[string]identity.FieldRule{}, nil
	}
	c, _ := h.resolve(r)
	return h.ids.FieldRules(r.Context(), c.user, typ)
}

// protectedField names a field the caller may not change: read-only or hidden.
func protectedField(rules map[string]identity.FieldRule, field string) bool {
	return rules[field] == identity.FieldReadOnly || rules[field] == identity.FieldHidden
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
	case errors.Is(err, content.ErrNotFound), errors.Is(err, content.ErrNotSingleton):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, content.ErrReferenced):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, content.ErrSingletonExists):
		writeError(w, http.StatusConflict, content.ErrSingletonExists.Error())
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
