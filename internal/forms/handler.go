package forms

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"math"
	"mime"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// maxBody caps one submission.
const maxBody = 64 << 10

// Options configures the public endpoints.
type Options struct {
	// Origins lists the sites whose pages may submit, such as https://example.org.
	Origins []string
	// Proxies are the proxies whose forwarded client address is believed.
	Proxies []netip.Addr
	// Limits counts submissions per client address; nil counts in this process.
	Limits identity.RateLimitStore
	// Mail sends the notifications of forms that name recipients.
	Mail MailSender
	// Now is the clock; nil uses the system one.
	Now func() time.Time
}

type handler struct {
	set   *Set
	store Store
	Options
}

// Handler serves the public form endpoints under /api/v1/forms/. Submissions need no sign-in.
func Handler(set *Set, store Store, opts Options) http.Handler {
	h := &handler{set: set, store: store, Options: opts}
	if h.Limits == nil {
		h.Limits = webauth.NewSignInLimiter()
	}
	if h.Now == nil {
		h.Now = time.Now
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/forms/{key}", h.definition)
	mux.HandleFunc("POST /api/v1/forms/{key}/submissions", h.submit)
	mux.HandleFunc("OPTIONS /api/v1/forms/{key}/submissions", h.preflight)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); slices.Contains(h.Origins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
		mux.ServeHTTP(w, r)
	})
}

type fieldJSON struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Label     string   `json:"label,omitempty"`
	Required  bool     `json:"required"`
	Multiple  bool     `json:"multiple,omitempty"`
	MaxLength int      `json:"max_length,omitempty"`
	Options   []string `json:"options,omitempty"`
}

func (h *handler) definition(w http.ResponseWriter, r *http.Request) {
	form, ok := h.set.Get(r.PathValue("key"))
	if !ok {
		problem(w, http.StatusNotFound, "not-found", "no such form", nil)
		return
	}
	fields := []fieldJSON{}
	for _, name := range form.Fields.FieldNames() {
		f := form.Fields.Fields[name]
		fields = append(fields, fieldJSON{Name: name, Type: string(f.Type), Label: f.Label, Required: f.Required,
			Multiple: f.Multiple, MaxLength: f.MaxLength, Options: f.Options.Values()})
	}
	reply(w, http.StatusOK, map[string]any{"key": form.Key, "honeypot": Honeypot, "fields": fields})
}

func (h *handler) preflight(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) submit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form, ok := h.set.Get(r.PathValue("key"))
	if !ok {
		problem(w, http.StatusNotFound, "not-found", "no such form", nil)
		return
	}
	// A browser says where the page came from. A program that is not a browser can claim anything,
	// so this keeps other sites' pages out; the limit and the honeypot deal with programs.
	if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains(h.Origins, origin) {
		problem(w, http.StatusForbidden, "forbidden", "this site may not submit the form", nil)
		return
	}
	// Only JSON: a browser asks permission before sending it across sites, unlike a plain form post.
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		problem(w, http.StatusUnsupportedMediaType, "invalid-request", "send application/json", nil)
		return
	}
	key := "form:" + webauth.ClientIP(r, h.Proxies)
	retry, blocked, err := h.Limits.Blocked(ctx, key)
	if err == nil && !blocked {
		err = h.Limits.RecordFailure(ctx, key) // every submission counts, not only refused ones
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		problem(w, http.StatusTooManyRequests, "rate-limited", "too many submissions", nil)
		return
	}
	var data map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&data); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			problem(w, http.StatusRequestEntityTooLarge, "invalid-request", "the submission is too large", nil)
			return
		}
		problem(w, http.StatusBadRequest, "invalid-request", "the body is not a JSON object", nil)
		return
	}
	if trap, _ := data[Honeypot].(string); trap != "" {
		// Answered as received, so the program learns nothing.
		reply(w, http.StatusCreated, map[string]string{"message": form.Message})
		return
	}
	delete(data, Honeypot)
	if problems := check(form.Fields, data); len(problems) > 0 {
		problem(w, http.StatusBadRequest, "invalid-record", "invalid submission", problems)
		return
	}
	now := h.Now().UTC()
	// Old submissions go when new ones arrive; no background job is needed.
	if err := h.store.Purge(ctx, form.Key, now.AddDate(0, 0, -form.RetentionDays)); err != nil {
		h.fail(w, r, err)
		return
	}
	submission := Submission{Form: form.Key, CreatedAt: now, Data: data}
	if _, err := h.store.Add(ctx, submission); err != nil {
		h.fail(w, r, err)
		return
	}
	// The submission is persisted already, so a mail failure is logged and the visitor is not told.
	// Sent synchronously before the response (with a bounded timeout) so Lambda cannot freeze mid-send.
	if h.Mail != nil && len(form.Notify) > 0 {
		mctx, mcancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		err := notify(mctx, h.Mail, form, submission)
		mcancel()
		if err != nil {
			slog.ErrorContext(ctx, "form notification", "form", form.Key, "err", err)
		}
	}
	reply(w, http.StatusCreated, map[string]string{"message": form.Message})
}

// check trims text, refuses what the form does not declare and runs the content validator.
func check(fields schema.Collection, data map[string]any) []map[string]string {
	var out []map[string]string
	add := func(field, message string) { out = append(out, map[string]string{"field": field, "message": message}) }
	for _, name := range slices.Sorted(maps.Keys(data)) {
		if _, declared := fields.Fields[name]; !declared {
			add(name, "is not part of the form")
		} else if s, ok := data[name].(string); ok {
			data[name] = strings.TrimSpace(s)
		}
	}
	for _, e := range fields.Validate(data) {
		add(e.Field, e.Message)
	}
	// A required box is a consent: it has to be ticked, not merely present.
	for name, f := range fields.Fields {
		if f.Type == schema.Boolean && f.Required && data[name] == false {
			add(name, "must be accepted")
		}
	}
	return out
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "form submission", "form", r.PathValue("key"), "err", err)
	problem(w, http.StatusInternalServerError, "internal-error", "could not take the submission", nil)
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// problem writes RFC 9457 details in the shape the rest of the API uses (ADR 0023).
func problem(w http.ResponseWriter, status int, slug, detail string, fields []map[string]string) {
	body := map[string]any{"type": "urn:umlaut:problem:" + slug, "title": http.StatusText(status), "status": status, "detail": detail, "error": detail}
	if fields != nil {
		body["errors"], body["fields"] = fields, fields
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
