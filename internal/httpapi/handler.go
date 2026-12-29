// Package httpapi serves the content API described by contracts/api (ADR 0002).
package httpapi

import (
	"context"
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
	"github.com/guttenbergovitz/umlaut/internal/webauth"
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
		limiter: webauth.NewSignInLimiter(),
	}
	for _, o := range opts {
		o(h)
	}
	mux, first := http.NewServeMux(), http.NewServeMux()
	for _, r := range h.routes() {
		r.Handler = h.guardBearer(r.Handler)
		to := mux
		if r.Pattern == bySlugRoute {
			to = first
		}
		registerRoutes(to, []route{r}, deprecations)
	}
	return h.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := first.Handler(r); pattern != "" {
			first.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}

// Sign-in limits, as in the reference product: 10 failures per 15 minutes per address
// and per login (ADR 0012).
const ()

// Option configures the handler.
type Option func(*handler)

// RateLimits replaces the in-process failure limit with a shared one, for several instances
// (ADR 0054). Nil keeps the default.
func RateLimits(s identity.RateLimitStore) Option {
	return func(h *handler) {
		if s != nil {
			h.limiter = s
		}
	}
}

// TrustedProxies names the proxies whose forwarded client address is believed.
func TrustedProxies(addrs ...netip.Addr) Option {
	return func(h *handler) { h.trusted = append(h.trusted, addrs...) }
}

type handler struct {
	svc        *content.Service
	ids        *identity.Service
	adminToken string
	limiter    identity.RateLimitStore
	trusted    []netip.Addr
	// previewSecret signs draft preview tokens (ADR 0053); empty disables previews.
	previewSecret []byte
	media         MediaPurger
}

// MediaPurger removes the files a media record leaves behind.
type MediaPurger interface {
	Purge(mediaID string) error
}

// Media removes the files of a media record when the record is purged.
func Media(m MediaPurger) Option {
	return func(h *handler) { h.media = m }
}

// stored returns a record as an editor sees it. One in the trash is not found: only its restore and
// purge routes name it (ADR 0078).
func (h *handler) stored(ctx context.Context, typ, id string) (content.Record, error) {
	rec, err := h.svc.Get(ctx, typ, id, false)
	if err == nil && rec.DeletedAt != nil {
		return content.Record{}, content.ErrNotFound
	}
	return rec, err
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
		c, err := r.Cookie(webauth.SessionCookie)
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

// nameActor records the caller on the request, so that history can say who wrote. Every write route
// asks for its scope before it writes, which is why this is the one place.
func nameActor(r *http.Request, name string) {
	*r = *r.WithContext(content.WithActor(r.Context(), name))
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
		nameActor(r, "API token")
		return c, identity.ScopeAll, true
	}
	if !c.authenticated {
		return c, identity.ScopeNone, true
	}
	nameActor(r, c.user.Login)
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
// an own scope allows only records the caller created (ADR 0012).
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
	ID                string         `json:"id"`
	Type              string         `json:"type"`
	Published         bool           `json:"published"`
	PublicCopyPending bool           `json:"public_copy_pending,omitempty"`
	Schedule          *scheduleJSON  `json:"schedule,omitempty"`
	Data              map[string]any `json:"data"`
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
		Code     string `json:"code"`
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
	if err == nil {
		err = h.ids.CheckSecondFactor(r.Context(), u, body.Code)
	}
	if errors.Is(err, identity.ErrSecondFactorRequired) {
		writeError(w, http.StatusUnauthorized, identity.ErrSecondFactorRequired.Error())
		return
	}
	if err != nil {
		if !h.signInFailed(w, r, ipKey, userKey, body.Login) {
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid login, password or code")
		return
	}
	h.clearFailures(r, userKey)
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
	pat, err := h.svc.PatternOf(r.PathValue("type"), q.Pattern)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	// A hidden field may not filter a read or order it: either would reveal its value.
	var hidden []fieldProblem
	for f := range q.Equal {
		if rules[f] == identity.FieldHidden {
			hidden = append(hidden, fieldProblem{Field: f, Message: "is not visible to your role"})
		}
	}
	if pat.Sort != "" && rules[pat.Sort] == identity.FieldHidden {
		hidden = append(hidden, fieldProblem{Field: "pattern", Message: "orders by a field that is not visible to your role"})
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
	locale := r.URL.Query().Get("locale")
	out := make([]recordJSON, 0, len(page.Items))
	for _, rec := range page.Items {
		if locale != "" {
			resolved, _, ok := content.ResolveLocale(h.svc.Model(), r.PathValue("type"), rec, locale, v.publishedOnly)
			if !ok {
				continue
			}
			rec = resolved
		}
		out = append(out, viewJSON(rec, rules))
	}
	if locale != "" {
		w.Header().Set("Content-Language", locale)
	}
	var next any // null on the last page
	if page.NextCursor != "" {
		next = page.NextCursor
		w.Header().Set("Link", nextPageLink(r, page.NextCursor))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": next})
}

// nextPageLink formats an RFC 8288 Link header pointing at the next cursor page while preserving
// the current path and query parameters.
func nextPageLink(r *http.Request, cursor string) string {
	q := r.URL.Query()
	q.Set("cursor", cursor)
	return `<` + r.URL.Path + `?` + q.Encode() + `>; rel="next"`
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	v, ok := h.readView(w, r, r.PathValue("type"))
	if !ok {
		return
	}
	rec, err := h.svc.Get(r.Context(), r.PathValue("type"), r.PathValue("id"), v.publishedOnly)
	if err == nil && rec.DeletedAt != nil {
		err = content.ErrNotFound
	}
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
	if rec, ok = h.inLocale(w, r, rec, v.publishedOnly); !ok {
		return
	}
	if !h.setETag(w, r, rec) {
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(rec, rules))
}

// inLocale resolves rec for the locale the request asks for and names the language served. It answers
// 404 and returns false when the record has nothing to show in it.
func (h *handler) inLocale(w http.ResponseWriter, r *http.Request, rec content.Record, public bool) (content.Record, bool) {
	locale := r.URL.Query().Get("locale")
	if locale == "" {
		return rec, true
	}
	resolved, served, ok := content.ResolveLocale(h.svc.Model(), rec.Type, rec, locale, public)
	if !ok {
		writeServiceError(w, content.ErrNotFound)
		return content.Record{}, false
	}
	if served != "" {
		w.Header().Set("Content-Language", served)
	}
	return resolved, true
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
	// Defaults follow the permission check: they are the model's values, not the caller's.
	if coll, typeErr := h.svc.Type(r.PathValue("type")); typeErr == nil && data != nil {
		coll.ApplyDefaults(data)
	}
	rec, err := h.svc.CreateOwned(r.Context(), r.PathValue("type"), data, owner)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !h.setETag(w, r, rec) {
		return
	}
	writeJSON(w, http.StatusCreated, viewJSON(rec, rules))
}

func (h *handler) publish(w http.ResponseWriter, r *http.Request) {
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionPublish) {
		return
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(r.Context(), wantRev)
	}
	rec, err := h.svc.Publish(ctx, r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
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
		stored, err = h.stored(r.Context(), r.PathValue("type"), r.PathValue("id"))
		if err != nil {
			writeServiceError(w, err)
			return
		}
		if f := keepProtected(rules, stored.Data, data); f != "" {
			writeError(w, http.StatusForbidden, "field "+f+" cannot be changed by your role")
			return
		}
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(r.Context(), wantRev)
	}
	rec, err := h.svc.Update(ctx, r.PathValue("type"), r.PathValue("id"), data)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !h.setETag(w, r, rec) {
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(rec, rules))
}

func (h *handler) unpublish(w http.ResponseWriter, r *http.Request) {
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionPublish) {
		return
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(r.Context(), wantRev)
	}
	rec, err := h.svc.Unpublish(ctx, r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
}

func (h *handler) discard(w http.ResponseWriter, r *http.Request) {
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionUpdate) {
		return
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(r.Context(), wantRev)
	}
	rec, err := h.svc.Discard(ctx, r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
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
	if _, err := h.stored(r.Context(), r.PathValue("type"), r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	revs, err := h.svc.Revisions(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	rules, err := h.fieldRules(r, r.PathValue("type"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	out := make([]revisionJSON, 0, len(revs))
	for _, rv := range revs {
		out = append(out, revisionJSON{
			Seq: rv.Seq, Published: rv.Published, Publication: rv.Publication,
			CreatedAt: rv.CreatedAt.Format(time.RFC3339Nano), Data: visibleData(rv.Data, rules),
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
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(r.Context(), wantRev)
	}
	rec, err := h.svc.Restore(ctx, r.PathValue("type"), r.PathValue("id"), seq)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	return json.NewDecoder(r.Body).Decode(v)
}

func toJSON(rec content.Record) recordJSON {
	return recordJSON{ID: rec.ID, Type: rec.Type, Published: rec.Published, PublicCopyPending: rec.PublicPending, Schedule: scheduleToJSON(rec.Schedule), Data: rec.Data}
}

// writeRecord answers with a record that leaves out the fields the caller's role may not see, on
// every route that returns one (umlaut-5um). A failed rule lookup fails the request.
func (h *handler) writeRecord(w http.ResponseWriter, r *http.Request, rec content.Record) {
	rules, err := h.fieldRules(r, rec.Type)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	if !h.setETag(w, r, rec) {
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(rec, rules))
}

// viewJSON is toJSON without the fields the caller's role may not see (ADR 0012).
func viewJSON(rec content.Record, rules map[string]identity.FieldRule) recordJSON {
	out := toJSON(rec)
	out.Data = visibleData(rec.Data, rules)
	return out
}

// visibleData copies the fields that are not hidden from the caller.
func visibleData(data map[string]any, rules map[string]identity.FieldRule) map[string]any {
	out := make(map[string]any, len(data))
	for k, v := range data {
		if rules[k] != identity.FieldHidden {
			out[k] = v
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
// keepProtected copies the stored values of read-only and hidden fields that data leaves out. It
// returns the name of a protected field that data tries to change, or "".
func keepProtected(rules map[string]identity.FieldRule, stored, data map[string]any) string {
	for f := range rules {
		if !protectedField(rules, f) {
			continue
		}
		want, has := stored[f]
		got, sent := data[f]
		switch {
		case sent && (!has || !reflect.DeepEqual(got, want)):
			return f
		case !sent && has:
			data[f] = want
		}
	}
	return ""
}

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
	case errors.Is(err, content.ErrNotTranslatable):
		writeError(w, http.StatusNotFound, "no translation for this type and locale")
	case errors.Is(err, content.ErrNotFound), errors.Is(err, content.ErrNotSingleton):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, content.ErrBusy):
		writeError(w, http.StatusConflict, content.ErrBusy.Error())
	case errors.Is(err, content.ErrNotTrashed):
		writeError(w, http.StatusConflict, content.ErrNotTrashed.Error())
	case errors.Is(err, content.ErrReferenced):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, content.ErrRevisionMismatch):
		writeError(w, http.StatusPreconditionFailed, "the record changed since the revision in If-Match")
	case errors.Is(err, content.ErrScheduleVersionMismatch):
		writeError(w, http.StatusPreconditionFailed, "the schedule changed since the schedule_version you sent")
	case errors.Is(err, content.ErrNotApproved):
		writeError(w, http.StatusConflict, content.ErrNotApproved.Error())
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
		out = append(out, fieldProblem{Field: fe.Field, Message: fe.Message})
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
