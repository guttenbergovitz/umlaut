package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/ui"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// Mailer sends one plain text message.
type Mailer interface {
	Send(ctx context.Context, to []string, subject, body string) error
}

// WithPasswordReset turns on the reset pages (ADR 0048). baseURL is the panel's public address;
// links are built from it and never from the request.
func WithPasswordReset(m Mailer, baseURL string) Option {
	return func(h *handler) {
		h.mailer, h.baseURL = m, strings.TrimRight(baseURL, "/")
		if h.resetFloor <= 0 {
			h.resetFloor = defaultResetFloor
		}
	}
}

// WithResetFloor overrides the minimum password-reset response latency floor (ADR 0072).
// Non-positive values keep the default 500ms floor; provided for tests.
func WithResetFloor(d time.Duration) Option {
	return func(h *handler) {
		if d > 0 {
			h.resetFloor = d
		} else {
			h.resetFloor = defaultResetFloor
		}
	}
}

const (
	resetPath         = "/admin/password-reset"
	defaultResetFloor = 500 * time.Millisecond
)

func (h *handler) resetRoutes(mux *http.ServeMux) {
	if h.mailer == nil {
		return
	}
	mux.HandleFunc("GET "+resetPath, h.resetRequestForm)
	mux.HandleFunc("POST "+resetPath, h.requestReset)
	mux.HandleFunc("GET "+resetPath+"/confirm", h.resetConfirmForm)
	mux.HandleFunc("POST "+resetPath+"/confirm", h.confirmReset)
}

func (h *handler) resetPage(w http.ResponseWriter, r *http.Request, status int, p ui.LoginProps) {
	// The confirm page has the secret in its address.
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	p.Eyebrow, p.Footer = "Editorial workspace", "A little order, kept."
	render(w, r, status, ui.Login(p))
}

func (h *handler) resetRequestForm(w http.ResponseWriter, r *http.Request) {
	h.resetPage(w, r, http.StatusOK, ui.LoginProps{Heading: "Reset your password.", Intro: "We will mail a link that works for 30 minutes.", Body: resetRequestForm()})
}

// requestReset answers the same body and comparable timing for every account. Reset mail is sent
// synchronously BEFORE writing the response so Lambda cannot freeze with an unsent message (umlaut-02c,
// ADR 0072), and a minimum response-time floor keeps timing from enumerating accounts.
func (h *handler) requestReset(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "malformed form", http.StatusBadRequest)
		return
	}
	who := strings.TrimSpace(r.PostForm.Get("login"))
	keys := []string{"reset-ip:" + webauth.ClientIP(r, h.trusted), "reset:" + strings.ToLower(who)}
	_, blocked, err := h.limiter.Blocked(r.Context(), keys...)
	if err == nil && !blocked {
		err = h.limiter.RecordFailure(r.Context(), keys...) // every request counts
	}
	if err != nil {
		http.Error(w, "could not check the limit", http.StatusInternalServerError)
		return
	}
	if blocked {
		h.resetPage(w, r, http.StatusTooManyRequests, ui.LoginProps{Heading: "Reset your password.", Error: "Too many requests. Wait and try again.", Body: resetRequestForm()})
		return
	}
	// Finish within a bounded budget before returning to Lambda Web Adapter (client disconnect does not
	// abandon an already-accepted reset request mid-send).
	floor := h.resetFloor
	if floor <= 0 {
		floor = defaultResetFloor
	}
	workCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
	h.sendResetLinks(workCtx, who)
	cancel()
	if rem := floor - time.Since(start); rem > 0 {
		timer := time.NewTimer(rem)
		<-timer.C
	}
	h.resetPage(w, r, http.StatusOK, ui.LoginProps{Heading: "Check your mail.", Intro: "If an account with an e-mail address matches, a link is on its way.", Body: backToSignIn()})
}

func (h *handler) sendResetLinks(ctx context.Context, who string) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	grants, err := h.accounts.RequestReset(ctx, who)
	if err != nil {
		slog.ErrorContext(ctx, "password reset request", "err", err)
		return
	}
	for _, g := range grants {
		body := "A new password was asked for the account " + g.User.Login + ".\n\n" +
			h.baseURL + resetPath + "/confirm?token=" + url.QueryEscape(g.Token) + "\n\n" +
			"The link works once, for 30 minutes. If you did not ask for it, ignore this message.\n"
		if err := h.mailer.Send(ctx, []string{g.User.Email}, "Reset your password", body); err != nil {
			slog.ErrorContext(ctx, "password reset mail", "account", g.User.Login, "err", err)
		}
	}
}

func (h *handler) resetConfirmForm(w http.ResponseWriter, r *http.Request) {
	h.resetPage(w, r, http.StatusOK, ui.LoginProps{Heading: "Choose a new password.", Body: resetConfirmForm(r.URL.Query().Get("token"))})
}

func (h *handler) confirmReset(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "malformed form", http.StatusBadRequest)
		return
	}
	token := r.PostForm.Get("token")
	err := h.accounts.CompleteReset(r.Context(), token, r.PostForm.Get("new"))
	switch {
	case err == nil:
		h.resetPage(w, r, http.StatusOK, ui.LoginProps{Heading: "Password changed.", Intro: "Sign in with the new password.", Body: backToSignIn()})
	case errors.Is(err, identity.ErrWeakPassword):
		h.resetPage(w, r, http.StatusUnprocessableEntity, ui.LoginProps{Heading: "Choose a new password.", Error: "The new password is too short.", Body: resetConfirmForm(token)})
	case errors.Is(err, identity.ErrNotFound):
		h.resetPage(w, r, http.StatusUnprocessableEntity, ui.LoginProps{Heading: "This link no longer works.", Intro: "It was used or has expired. Ask for a new one.", Body: resetRequestForm()})
	default:
		slog.ErrorContext(r.Context(), "password reset", "err", err)
		http.Error(w, "could not change the password", http.StatusInternalServerError)
	}
}
