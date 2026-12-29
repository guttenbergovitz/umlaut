// Package admin is the presentation layer of the admin panel (ADR 0017). It turns HTTP requests
// into calls on the identity service and renders pages with the ui kit. It holds no rules of its
// own: the service decides who may sign in and what a session may do.
package admin

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/forms"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

// Accounts is what the panel needs from the identity service. It is declared here, where it is
// used, so the panel depends on these calls only.
// Sessions is what the admin panel needs to sign people in and out and to check their CSRF tokens.
type Sessions interface {
	StartSession(ctx context.Context, login, password, code string) (identity.Started, error)
	SessionUser(ctx context.Context, token string) (identity.User, error)
	SessionCSRF(ctx context.Context, token string) (string, error)
	VerifyCSRF(ctx context.Context, token, csrf string) error
	EndSession(ctx context.Context, token string) error
}

// Permissions says what a signed-in user may do with a content type.
type Permissions interface {
	// Scope says which records of a type the user may act on with act.
	Scope(ctx context.Context, u identity.User, typ string, act identity.Action) (identity.Scope, error)
	GrantedScope(ctx context.Context, u identity.User, typ string, act identity.Action) (identity.Scope, error)
	// FieldRules says which fields of a type the user may see, edit or not see at all.
	FieldRules(ctx context.Context, u identity.User, typ string) (map[string]identity.FieldRule, error)
}

// Accounts is everything the admin panel asks of identity.
// Users is what the users page needs from the identity service. Each call is checked there
// against the viewer's users.manage right.
type Users interface {
	ListUsers(ctx context.Context, actor identity.User) ([]identity.User, error)
	CreateUser(ctx context.Context, actor identity.User, login, pw, role string) (identity.User, error)
	SetRole(ctx context.Context, actor identity.User, userID, role string) error
	SetStatus(ctx context.Context, actor identity.User, userID string, status identity.Status) error
	SetPassword(ctx context.Context, actor identity.User, userID, pw string) error
	SetEmail(ctx context.Context, actor identity.User, userID, email string) error
	ListRoles(ctx context.Context, actor identity.User) ([]identity.Role, error)
	ListTokens(ctx context.Context, actor identity.User, userID string) ([]identity.Token, error)
	RevokeToken(ctx context.Context, actor identity.User, id string) error
}

// Roles is what the roles page needs from the identity service. The identity service checks each
// call against users.manage.
type Roles interface {
	CreateRole(ctx context.Context, actor identity.User, slug, name, description string) (identity.Role, error)
	DeleteRole(ctx context.Context, actor identity.User, slug string) error
	SetGrant(ctx context.Context, actor identity.User, role, typ string, act identity.Action, scope identity.Scope) error
	SetFieldRule(ctx context.Context, actor identity.User, role, typ, field string, rule identity.FieldRule) error
	RoleType(ctx context.Context, actor identity.User, role, typ string) (map[identity.Action]identity.Scope, map[string]identity.FieldRule, error)
}

// Own is what an account page needs: the caller's password and tokens. The identity service only
// ever acts on the caller's own account.
type Own interface {
	OwnTokens(ctx context.Context, actor identity.User) ([]identity.Token, error)
	ChangeOwnPassword(ctx context.Context, actor identity.User, current, next string) error
	RevokeOwnTokenByID(ctx context.Context, actor identity.User, id string) error
	IssueOwnToken(ctx context.Context, actor identity.User) (string, error)
	OwnSecondFactor(ctx context.Context, actor identity.User) (identity.SecondFactorState, error)
	EnrolOwnTOTP(ctx context.Context, actor identity.User) (string, error)
	ConfirmOwnTOTP(ctx context.Context, actor identity.User, code string) ([]string, error)
}

type Accounts interface {
	SSOAccounts
	Sessions
	Permissions
	Own
	Users
	Roles
	RequestReset(ctx context.Context, who string) ([]identity.ResetGrant, error)
	CompleteReset(ctx context.Context, token, pw string) error
	Record(ctx context.Context, ev identity.AuditEvent) error
	Audit(ctx context.Context, actor identity.User, limit int) ([]identity.AuditEvent, error)
}

// Content is what the admin panel reads from the content service.
type Content interface {
	TypeNames() []string
	Type(typ string) (schema.Collection, error)
	ListPage(ctx context.Context, typ string, publicOnly bool, q content.ListQuery) (content.Page, error)
	Get(ctx context.Context, typ, id string, publicOnly bool) (content.Record, error)
	ListTrash(ctx context.Context, typ string) ([]content.Record, error)
	TermLabel(ctx context.Context, typ string, rec content.Record, publicOnly bool, ownedBy string, hidden []string) string
	DraftRevision(ctx context.Context, typ, id string) (int, error)
	Trash(ctx context.Context, typ, id string) (content.Record, error)
	RestoreFromTrash(ctx context.Context, typ, id string) (content.Record, error)
	CreateOwned(ctx context.Context, typ string, data map[string]any, owner string) (content.Record, error)
	Update(ctx context.Context, typ, id string, data map[string]any) (content.Record, error)
	Publish(ctx context.Context, typ, id string) (content.Record, error)
	NeedsApproval(typ string) bool
	Publishable(ctx context.Context, typ, id string) error
	RequestReview(ctx context.Context, typ, id string) (content.Record, error)
	Decide(ctx context.Context, typ, id string, approve bool, note string) (content.Record, error)
	Unpublish(ctx context.Context, typ, id string) (content.Record, error)
	Delete(ctx context.Context, typ, id string) error
	Discard(ctx context.Context, typ, id string) (content.Record, error)
	Usage(ctx context.Context, typ, id string) ([]content.Reference, error)
	Singleton(ctx context.Context, typ string) (content.Record, error)
	Revisions(ctx context.Context, typ, id string) ([]content.Revision, error)
	Options(ctx context.Context, typ string, q content.OptionQuery) ([]content.Option, error)
	Count(ctx context.Context, typ string, publicOnly bool, ownedBy string) (content.Counts, error)
	Translatable(typ, locale string) error
	TranslationLocales(typ string) []string
	SetTranslation(ctx context.Context, typ, id, locale string, overlay map[string]any) (content.Record, error)
}

// session is the signed-in state a page needs, carried in the request context.
type session struct {
	user  identity.User
	token string
	csrf  string
}

type sessionKey struct{}

func sessionFrom(ctx context.Context) session {
	s, _ := ctx.Value(sessionKey{}).(session)
	return s
}

type handler struct {
	// videos asks video providers about pasted links.
	videos   *http.Client
	accounts Accounts
	data     Content
	trusted  []netip.Addr
	limiter  identity.RateLimitStore
	media    Media
	// mailer and baseURL are set when password reset is on (ADR 0048).
	mailer     Mailer
	baseURL    string
	resetFloor time.Duration
	sso        SSO
	// previewSecret signs the draft preview links shown on saved records (ADR 0053); empty hides them.
	previewSecret []byte
	// previewURL is the site address for types without their own preview_url (ADR 0058).
	previewURL string
	// forms and submissions are set when the installation serves forms (ADR 0059).
	forms          *forms.Set
	submissions    forms.Store
	webhookHistory webhook.HistoryStore
}

// WithRateLimits replaces the in-process sign-in limit with a shared one (ADR 0054). Nil keeps
// the default.
func WithRateLimits(s identity.RateLimitStore) Option {
	return func(h *handler) {
		if s != nil {
			h.limiter = s
		}
	}
}

// New returns the admin panel's HTTP handler, mounted under /admin/. trusted lists the proxy
// addresses whose forwarded client address is believed.
func New(accounts Accounts, data Content, trusted []netip.Addr, opts ...Option) http.Handler {
	h := &handler{accounts: accounts, data: data, trusted: trusted, limiter: webauth.NewSignInLimiter(), videos: &http.Client{}}
	for _, o := range opts {
		o(h)
	}
	mux := http.NewServeMux()
	// Each kit file is its own route, so no asset path can shadow a type's routes such as /admin/{type}/options.
	assets := ui.Assets()
	serveAssets := http.StripPrefix("/admin/assets/", http.FileServerFS(assets))
	err := fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			mux.Handle("GET /admin/assets/"+path, serveAssets)
		}
		return err
	})
	if err != nil {
		panic(err)
	}
	mux.HandleFunc("GET /admin/login", h.loginForm)
	mux.HandleFunc("POST /admin/login", h.signIn)
	h.resetRoutes(mux)
	mux.HandleFunc("GET /admin/sso/start", h.ssoStart)
	mux.HandleFunc("GET /admin/sso/callback", h.ssoCallback)
	mux.HandleFunc("POST /admin/logout", h.requireSession(h.logout))
	mux.HandleFunc("GET /admin/{$}", h.requireSession(h.home))
	mux.HandleFunc("GET /admin/records/{id}/schedule", h.requireSession(h.byRecordID(func(w http.ResponseWriter, r *http.Request, typ, id string) {
		h.schedulePage(w, r, typ, id, "", http.StatusOK)
	})))
	mux.HandleFunc("POST /admin/records/{id}/schedule", h.requireSession(h.byRecordID(h.setSchedule)))
	mux.HandleFunc("POST /admin/records/{id}/schedule/cancel", h.requireSession(h.byRecordID(h.cancelSchedule)))
	mux.HandleFunc("GET /admin/audit", h.requireSession(h.auditPage))
	mux.HandleFunc("GET /admin/webhooks", h.requireSession(h.webhooksPage))
	mux.HandleFunc("GET /admin/schema", h.requireSession(h.schemaPage))
	mux.HandleFunc("GET /admin/search", h.requireSession(h.paletteSearch))
	mux.HandleFunc("GET /admin/video-lookup", h.requireSession(h.videoLookup))
	mux.HandleFunc("GET /admin/records/{id}/translations/{locale}", h.requireSession(h.byRecordID(h.translationForm)))
	mux.HandleFunc("POST /admin/records/{id}/translations/{locale}", h.requireSession(h.byRecordID(h.saveTranslation)))
	mux.HandleFunc("GET /admin/records/{id}/usage", h.requireSession(h.byRecordID(h.usagePage)))
	mux.HandleFunc("GET /admin/records/{id}/site-preview", h.requireSession(h.byRecordID(h.sitePreview)))
	mux.HandleFunc("GET /admin/records/{id}/edit", h.requireSession(h.byRecordID(h.redirectToRecord)))
	mux.HandleFunc("GET /admin/records/{id}/drawer/edit", h.requireSession(h.byRecordID(h.showDrawer)))
	mux.HandleFunc("POST /admin/records/{id}/drawer/edit", h.requireSession(h.byRecordID(h.saveDrawerFor)))
	mux.HandleFunc("GET /admin/{type}/options", h.requireSession(h.pickerOptions))
	mux.HandleFunc("GET /admin/{type}/titles", h.requireSession(h.typeTitles))
	mux.HandleFunc("GET /admin/titles", h.requireSession(h.allTitles))
	mux.HandleFunc("GET /admin/{type}/drawer/new", h.requireSession(h.newDrawer))
	mux.HandleFunc("POST /admin/{type}/drawer/new", h.requireSession(h.createDrawer))
	mux.HandleFunc("GET /admin/users", h.requireSession(h.usersPage))
	mux.HandleFunc("POST /admin/users", h.requireSession(h.createUser))
	mux.HandleFunc("GET /admin/users/{id}/account", h.requireSession(h.userPage))
	mux.HandleFunc("POST /admin/users/{id}/role", h.requireSession(h.setUserRole))
	mux.HandleFunc("POST /admin/users/{id}/status", h.requireSession(h.setUserStatus))
	mux.HandleFunc("POST /admin/users/{id}/password", h.requireSession(h.setUserPassword))
	mux.HandleFunc("POST /admin/users/{id}/email", h.requireSession(h.setUserEmail))
	mux.HandleFunc("GET /admin/account", h.requireSession(h.accountPage))
	mux.HandleFunc("POST /admin/account/password", h.requireSession(h.changePassword))
	mux.HandleFunc("POST /admin/account/tokens", h.requireSession(h.issueOwnToken))
	mux.HandleFunc("POST /admin/account/tokens/{id}/revoke", h.requireSession(h.revokeOwnToken))
	mux.HandleFunc("POST /admin/account/totp/enrol", h.requireSession(h.enrolOwnTOTP))
	mux.HandleFunc("POST /admin/account/totp/confirm", h.requireSession(h.confirmOwnTOTP))
	mux.HandleFunc("GET /admin/roles", h.requireSession(h.rolesPage))
	mux.HandleFunc("POST /admin/roles", h.requireSession(h.createRole))
	mux.HandleFunc("POST /admin/roles/{slug}/delete", h.requireSession(h.deleteRole))
	mux.HandleFunc("GET /admin/roles/{slug}/types/{type}", h.requireSession(h.roleTypePage))
	mux.HandleFunc("POST /admin/roles/{slug}/types/{type}", h.requireSession(h.saveRoleType))
	mux.HandleFunc("GET /admin/users/{id}/tokens", h.requireSession(h.tokensPage))
	mux.HandleFunc("POST /admin/users/{id}/tokens/{token}/revoke", h.requireSession(h.revokeToken))
	if h.forms != nil {
		mux.HandleFunc("GET /admin/inbox/{key}/submissions", h.requireSession(h.inbox))
		mux.HandleFunc("GET /admin/inbox/{key}/export.csv", h.requireSession(h.exportSubmissions))
		mux.HandleFunc("POST /admin/inbox/{key}/{id}/{op}", h.requireSession(h.changeSubmission))
	}
	if h.media != nil {
		mux.HandleFunc("GET /admin/media/upload", h.requireSession(h.uploadForm))
		mux.HandleFunc("POST /admin/media/upload", h.requireSession(h.uploadMedia))
	}
	mux.Handle("/admin/", http.HandlerFunc(h.typeRoutes))
	return mux
}

// requireSession lets a request through only with a live session. Otherwise it sends the
// browser to the sign-in page.
func (h *handler) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(webauth.SessionCookie)
		if err != nil {
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		u, err := h.accounts.SessionUser(r.Context(), c.Value)
		if err != nil {
			webauth.ClearSessionCookie(w)
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		csrf, err := h.accounts.SessionCSRF(r.Context(), c.Value)
		if err != nil {
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey{}, session{user: u, token: c.Value, csrf: csrf})
		ctx = content.WithActor(ctx, u.Login)
		next(w, r.WithContext(ctx))
	}
}

func (h *handler) loginForm(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, h.loginPage(loginView{}))
}

func (h *handler) signIn(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "malformed form", http.StatusBadRequest)
		return
	}
	login := r.PostForm.Get("login")
	ipKey, userKey := webauth.SignInKeys(r, h.trusted, login)
	retry, blocked, limitErr := h.limiter.Blocked(r.Context(), ipKey, userKey)
	if limitErr != nil {
		http.Error(w, "could not check the sign-in limit", http.StatusInternalServerError)
		return
	}
	if blocked {
		h.audit(r, "login.rate_limited", login)
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Max(1, math.Ceil(retry.Seconds())))))
		render(w, r, http.StatusTooManyRequests, h.loginPage(loginView{Login: login, Error: "Too many failed sign-in attempts. Wait and try again."}))
		return
	}
	started, err := h.accounts.StartSession(r.Context(), login, r.PostForm.Get("password"), r.PostForm.Get("code"))
	switch {
	case errors.Is(err, identity.ErrSecondFactorRequired):
		render(w, r, http.StatusUnauthorized, h.loginPage(loginView{Login: login, Error: "Enter the code from your authenticator app or a recovery code."}))
		return
	case errors.Is(err, identity.ErrInvalidCredentials), errors.Is(err, identity.ErrInvalidCode):
		h.audit(r, "login.failed", login)
		if countErr := h.limiter.RecordFailure(r.Context(), ipKey, userKey); countErr != nil {
			http.Error(w, "could not check the sign-in limit", http.StatusInternalServerError)
			return
		}
		render(w, r, http.StatusUnauthorized, h.loginPage(loginView{Login: login, Error: "Login, password or code is wrong."}))
		return
	case err != nil:
		http.Error(w, "could not start a session", http.StatusInternalServerError)
		return
	}
	_ = h.limiter.Clear(r.Context(), userKey) // an error only leaves the count in place
	webauth.SetSessionCookie(w, r, started.Token, h.trusted...)
	http.Redirect(w, r, "/admin/", http.StatusSeeOther)
}

func (h *handler) home(w http.ResponseWriter, r *http.Request) {
	h.dashboard(w, r)
}

// logout ends the session. The CSRF token from the page must match, so another site cannot sign
// the viewer out.
func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "malformed form", http.StatusBadRequest)
		return
	}
	s := sessionFrom(r.Context())
	if err := h.accounts.VerifyCSRF(r.Context(), s.token, r.PostForm.Get("csrf_token")); err != nil {
		http.Error(w, "missing or wrong CSRF token", http.StatusForbidden)
		return
	}
	if err := h.accounts.EndSession(r.Context(), s.token); err != nil {
		http.Error(w, "could not end the session", http.StatusInternalServerError)
		return
	}
	webauth.ClearSessionCookie(w)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// audit records an anonymous sign-in event. It never stores the password.
func (h *handler) audit(r *http.Request, action, login string) {
	_ = h.accounts.Record(r.Context(), identity.AuditEvent{Actor: "anonymous", Action: action, Target: login})
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = c.Render(r.Context(), w)
}
