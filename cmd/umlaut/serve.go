package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/forms"
	"github.com/guttenbergovitz/umlaut/internal/httpapi"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/identity/password"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
	"github.com/guttenbergovitz/umlaut/internal/oidc"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/sesmail"
	"github.com/guttenbergovitz/umlaut/internal/smtpmail"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
	"github.com/guttenbergovitz/umlaut/internal/store/dynamostore"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

// app is what serve runs: the listen address, the whole handler, a cleanup for the database, and the
// media service, so tests and the command share one assembly.
type app struct {
	addr    string
	handler http.Handler
	cleanup func()
	media   *media.Service
}

// defaultMaxUploadBytes is the upload limit when UMLAUT_MEDIA_MAX_BYTES is not set (ADR 0049).
const defaultMaxUploadBytes = 20 << 20

// buildServer reads the serve flags and the environment, loads the content model, opens
// the store, and returns the listen address, the handler, and a function that releases the
// store. It does not start listening, so the configuration can be tested.
func buildServer(args []string, getenv func(string) string) (string, http.Handler, func(), error) {
	a, err := buildApp(args, getenv)
	if err != nil {
		return "", nil, nil, err
	}
	return a.addr, a.handler, a.cleanup, nil
}

// appPasswordCost defaults to production Argon2id parameters; tests override it via TestMain
// using password.Minimal() so test logins do not run 64 MiB KDF rounds.
var appPasswordCost = password.Default

func buildApp(args []string, getenv func(string) string) (app, error) {
	if err := checkAdminToken(getenv("UMLAUT_ADMIN_TOKEN")); err != nil {
		return app{}, err
	}
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	schemaPath := fs.String("schema", "", "path to the content model YAML (required)")
	addr := fs.String("addr", "127.0.0.1:3000", "address to listen on")
	dbPath := fs.String("db", "", "SQLite file for durable storage; empty keeps records in memory")
	dynamoPrefix := fs.String("dynamodb-prefix", "", "DynamoDB table prefix for AWS storage (mutually exclusive with --db)")
	dynamoEnsure := fs.Bool("dynamodb-ensure-tables", false, "create missing DynamoDB tables on start")
	accept := fs.Bool("accept-schema-change", false, "start even when the model has breaking changes (ADR 0010)")
	snapshotDir := fs.String("snapshot-dir", "", "write the public copy of published records to this directory")
	snapshotS3 := fs.String("snapshot-s3", "", "write the public copy to this S3 bucket (AWS settings from the environment)")
	skipSync := fs.Bool("skip-startup-sync", false, "do not rewrite the public copy and slug claims on start; for hosts that start often, such as Lambda")
	formsPath := fs.String("forms", getenv("UMLAUT_FORMS_PATH"), "path to the forms YAML; empty serves no forms")
	webhooksPath := fs.String("webhooks", getenv("UMLAUT_WEBHOOKS_PATH"), "path to the webhooks YAML; empty emits no change notifications")
	snapshotPublicURL := fs.String("snapshot-public-url", getenv("UMLAUT_SNAPSHOT_PUBLIC_URL"), "public base URL of the snapshot distribution used in media asset URLs")
	if err := fs.Parse(args); err != nil {
		return app{}, err
	}
	if *schemaPath == "" {
		return app{}, errors.New("serve: --schema is required")
	}
	data, err := os.ReadFile(*schemaPath)
	if err != nil {
		return app{}, fmt.Errorf("read schema: %w", err)
	}
	model, err := schema.Load(data)
	if err != nil {
		return app{}, fmt.Errorf("schema %s: %w", *schemaPath, err)
	}

	if *dbPath != "" && *dynamoPrefix != "" {
		return app{}, errors.New("serve: use one of --db and --dynamodb-prefix, not both")
	}
	var saveBaseline func() error
	var repo content.Repository = content.NewMemoryRepository()
	var idRepo identity.Repository = memory.New()
	var oidcFlowStore oidc.FlowStore
	var rateLimits identity.RateLimitStore // nil: each handler limits in process
	var writeLock content.Locker
	formStore := forms.NewMemoryStore()
	var webhookHistory webhook.HistoryStore = webhook.NewMemoryHistory()
	cleanup := func() {}
	ok := false
	defer func() {
		if !ok {
			cleanup()
		}
	}()
	envAccept := getenv("UMLAUT_ACCEPT_SCHEMA_CHANGE") == "true" || getenv("UMLAUT_ACCEPT_SCHEMA_CHANGE") == "1"
	if *dbPath != "" {
		store, openErr := sqlitestore.Open(*dbPath)
		if openErr != nil {
			return app{}, fmt.Errorf("open database: %w", openErr)
		}
		cleanup = func() { _ = store.Close() }
		commit, gateErr := gateModel(store, model, data, *accept || envAccept)
		if gateErr != nil {
			return app{}, gateErr
		}
		// The pattern indexes follow the model at every start (ADR 0052). Creating them is idempotent.
		if idxErr := store.EnsureIndexes(context.Background(), model); idxErr != nil {
			return app{}, fmt.Errorf("access pattern indexes: %w", idxErr)
		}
		saveBaseline = commit
		repo = store
		idRepo = store.Identity()
		formStore = store.Forms()
		webhookHistory = store.WebhookHistory()
	} else if *dynamoPrefix != "" {
		cStore, iStore, dynErr := openDynamoDB(context.Background(), *dynamoPrefix, model, *dynamoEnsure)
		if dynErr != nil {
			return app{}, dynErr
		}
		commit, gateErr := gateModel(cStore, model, data, *accept || envAccept)
		if gateErr != nil {
			return app{}, gateErr
		}
		saveBaseline = commit
		repo = cStore
		idRepo = iStore
		formStore = iStore.Forms()
		webhookHistory = iStore.WebhookHistory()
		oidcFlowStore = dynamostore.NewFlowStore(iStore)
		rateLimits = dynamostore.NewRateLimitStore(iStore, webauth.MaxFailures, webauth.FailureWindow, nil)
		writeLock = dynamostore.NewWriteLock(iStore)
	}
	totpKey, err := parseTOTPKey(getenv("UMLAUT_TOTP_KEY"))
	if err != nil {
		return app{}, err
	}
	ids := identity.NewService(idRepo, identity.WithTOTPKey(totpKey), identity.WithPasswordCost(appPasswordCost))
	if err = bootstrapAdmin(context.Background(), ids, getenv); err != nil {
		return app{}, err
	}
	proxies, err := trustedProxies(getenv("UMLAUT_TRUSTED_PROXIES"))
	if err != nil {
		return app{}, err
	}
	svc := content.NewService(model, repo)
	svc.SetLocker(writeLock)
	sink, err := newSnapshotSink(context.Background(), *snapshotDir, *snapshotS3)
	if err != nil {
		return app{}, err
	}
	mediaSvc, err := newMedia(getenv, svc)
	if err != nil {
		return app{}, err
	}
	if sink != nil {
		svc.SetPublisher(snapshot.New(sink, snapshot.WithModel(model),
			snapshot.WithMediaProvider(media.NewPublicAssetProvider(mediaSvc, *snapshotPublicURL))))
	}
	if !*skipSync {
		if err = syncStored(context.Background(), svc); err != nil {
			return app{}, err
		}
	}
	previewSecret, err := parsePreviewSecret(getenv("UMLAUT_PREVIEW_SECRET"))
	if err != nil {
		return app{}, err
	}
	api := httpapi.NewHandlerWithIdentity(svc, ids, getenv("UMLAUT_ADMIN_TOKEN"), httpapi.TrustedProxies(proxies...), httpapi.PreviewSecret(previewSecret), httpapi.RateLimits(rateLimits), httpapi.Media(mediaSvc))
	mux := http.NewServeMux()
	ssoCfg, ssoOn, err := oidc.ConfigFromEnv(getenv)
	if err != nil {
		return app{}, err
	}
	previewURL, err := parsePreviewURL(getenv("UMLAUT_PREVIEW_URL"), previewSecret)
	if err != nil {
		return app{}, err
	}
	adminOpts := []admin.Option{admin.WithMedia(mediaSvc), admin.WithPreview(previewSecret), admin.WithPreviewURL(previewURL), admin.WithRateLimits(rateLimits), admin.WithWebhooks(webhookHistory)}
	if ssoOn {
		var oidcOpts []oidc.Option
		if oidcFlowStore != nil {
			oidcOpts = append(oidcOpts, oidc.WithFlowStore(oidcFlowStore))
		}
		adminOpts = append(adminOpts, admin.WithSSO(oidc.New(ssoCfg, oidcOpts...)))
	}
	mailer, err := newMailer(getenv)
	if err != nil {
		return app{}, err
	}
	if *webhooksPath != "" {
		whSet, werr := loadWebhookSet(*webhooksPath, getenv)
		if werr != nil {
			return app{}, werr
		}
		notifier, stopNotifier, nerr := newWebhookNotifier(context.Background(), whSet, webhookHistory, getenv)
		if nerr != nil {
			return app{}, nerr
		}
		svc.SetChangeNotifier(notifier)
		previousCleanup := cleanup
		cleanup = func() {
			if stopErr := stopNotifier(); stopErr != nil {
				_ = stopErr
			}
			previousCleanup()
		}
	}
	// Reset needs a mail server and the panel's public address (ADR 0048).
	if base := getenv("UMLAUT_PUBLIC_BASE_URL"); mailer != nil && base != "" {
		if err = checkBaseURL(base); err != nil {
			return app{}, err
		}
		adminOpts = append(adminOpts, admin.WithPasswordReset(mailer, base))
	}
	if *formsPath != "" {
		set, ferr := loadForms(*formsPath, model)
		if ferr != nil {
			return app{}, ferr
		}
		if ferr = checkFormMail(set, mailer); ferr != nil {
			return app{}, ferr
		}
		mountPublicForms := true
		if getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
			// On production Lambda stacks public forms need explicit opt-in and FormsOrigins (ADR 0072).
			if getenv("UMLAUT_PUBLIC_FORMS_ENABLED") != "true" || strings.TrimSpace(getenv("UMLAUT_FORMS_ORIGINS")) == "" {
				mountPublicForms = false
				slog.Warn("public forms endpoints not mounted on Lambda: require UMLAUT_PUBLIC_FORMS_ENABLED=true and non-empty UMLAUT_FORMS_ORIGINS")
			}
		}
		if mountPublicForms {
			mux.Handle("/api/v1/forms/", forms.Handler(set, formStore, forms.Options{
				Origins: splitList(getenv("UMLAUT_FORMS_ORIGINS")), Proxies: proxies, Mail: mailer, Limits: rateLimits,
			}))
		}
		adminOpts = append(adminOpts, admin.WithForms(set, formStore))
	}
	mux.Handle("/admin/", admin.New(ids, svc, proxies, adminOpts...))
	if getenv("UMLAUT_CATALOGUE") == "1" {
		mux.Handle("GET /dev/catalogue", catalogueHandler())
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": version})
	})
	mux.Handle("/", api)
	mux.Handle("GET /media/", mediaSvc.Handler())
	if saveBaseline != nil {
		if err := saveBaseline(); err != nil {
			return app{}, fmt.Errorf("save the content model: %w", err)
		}
	}
	var root http.Handler = mux
	if getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		root = behindFunctionURLWithSecret(getenv("UMLAUT_ORIGIN_SECRET"), mux)
	}
	if getenv("AWS_LAMBDA_FUNCTION_NAME") == "" {
		// Local single-process runner (ADR 0073): checks on start and every 5 s, drains on cleanup.
		// On Lambda the frozen-instance loop is replaced by EventBridge rate(1 minute) -> WorkerFunction.
		loop := startScheduleLoop(context.Background(), svc, localScheduleInterval)
		previousCleanup := cleanup
		cleanup = func() {
			loop.Stop()
			previousCleanup()
		}
	}
	ok = true
	return app{addr: *addr, handler: root, cleanup: cleanup, media: mediaSvc}, nil
}

type mailSender interface {
	Send(ctx context.Context, to []string, subject, body string) error
}

// newMailer builds the mail sender: SES v2 API over HTTPS when UMLAUT_SES_REGION is set (Lambda, ADR 0072),
// or SMTP when UMLAUT_SMTP_URL is set (local Mailpit and non-AWS deployments); nil when neither is set.
func newMailer(getenv func(string) string) (mailSender, error) {
	if region := getenv("UMLAUT_SES_REGION"); region != "" {
		from := getenv("UMLAUT_SMTP_FROM")
		if from == "" {
			return nil, errors.New("serve: UMLAUT_SES_REGION needs UMLAUT_SMTP_FROM (verified SES sender address)")
		}
		cfg, err := awscfg.LoadDefaultConfig(context.Background(), awscfg.WithRegion(region))
		if err != nil {
			return nil, fmt.Errorf("serve: SES mail config: %w", err)
		}
		m, err := sesmail.NewWithClient(sesv2.NewFromConfig(cfg), from)
		if err != nil {
			return nil, err
		}
		return m, nil
	}
	server := getenv("UMLAUT_SMTP_URL")
	if server == "" {
		return nil, nil
	}
	mailer, err := smtpmail.NewMailer(server, getenv("UMLAUT_SMTP_FROM"))
	if err != nil {
		return nil, fmt.Errorf("serve: mail: %w", err)
	}
	return mailer, nil
}

// checkFormMail stops the start when a form promises mail that cannot be sent, instead of losing
// notifications quietly.
func checkFormMail(set *forms.Set, mailer mailSender) error {
	for _, key := range set.Keys() {
		if f, _ := set.Get(key); len(f.Notify) > 0 && mailer == nil {
			return fmt.Errorf("serve: form %s has notify, so UMLAUT_SMTP_URL and UMLAUT_SMTP_FROM must be set", key)
		}
	}
	return nil
}

// checkBaseURL accepts an absolute address. Reset links carry a secret, so plain HTTP is for this
// machine only.
func checkBaseURL(base string) error {
	u, err := url.Parse(base)
	local := err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
	if err != nil || u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || !local)) || u.RawQuery != "" {
		return errors.New("serve: UMLAUT_PUBLIC_BASE_URL must be the panel's https address")
	}
	return nil
}

// loadForms reads the forms file. A collection named forms would share the forms' address.
func loadForms(path string, model *schema.Model) (*forms.Set, error) {
	if _, taken := model.Collections["forms"]; taken {
		return nil, errors.New("serve: a collection named forms cannot be served together with --forms")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read forms: %w", err)
	}
	set, err := forms.Load(data)
	if err != nil {
		return nil, fmt.Errorf("forms %s: %w", path, err)
	}
	// Role grants name forms and collections alike, so one name cannot mean both.
	for _, key := range set.Keys() {
		if _, taken := model.Collections[key]; taken {
			return nil, fmt.Errorf("forms %s: %s is already the name of a collection", path, key)
		}
	}
	return set, nil
}

// splitList reads a comma-separated setting.
func splitList(v string) []string {
	var out []string
	for part := range strings.SplitSeq(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// parseTOTPKey reads UMLAUT_TOTP_KEY, the base64 key that seals second-factor secrets (ADR 0048).
// Unset is allowed: the second factor then cannot be set up, and existing sign-ins are unchanged.
func parseTOTPKey(v string) ([]byte, error) {
	if v == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(key) != 32 {
		return nil, errors.New("UMLAUT_TOTP_KEY must be 32 bytes, base64 encoded")
	}
	return key, nil
}

// syncStored brings the public copy and the slug claims up to date with the stored records.
func syncStored(ctx context.Context, svc *content.Service) error {
	if err := svc.SyncPublic(ctx); err != nil {
		return fmt.Errorf("write public copy: %w", err)
	}
	conflicts, err := svc.ClaimExisting(ctx)
	if err != nil {
		return fmt.Errorf("claim slugs: %w", err)
	}
	for _, c := range conflicts {
		_, _ = fmt.Fprintf(os.Stderr, "umlaut: %s; the record keeps no claim on it until an editor changes it\n", c)
	}
	return nil
}

// parsePreviewSecret reads UMLAUT_PREVIEW_SECRET, the key that signs draft preview tokens (ADR 0053).
// Unset disables previews. A short key stops the start, as the signer would refuse it anyway.
func parsePreviewSecret(v string) ([]byte, error) {
	if v == "" {
		return nil, nil
	}
	if len(v) < 32 {
		return nil, errors.New("UMLAUT_PREVIEW_SECRET must be at least 32 bytes")
	}
	return []byte(v), nil
}

// parsePreviewURL reads UMLAUT_PREVIEW_URL, the site address drafts open at (ADR 0058).
func parsePreviewURL(v string, secret []byte) (string, error) {
	if v == "" {
		return "", nil
	}
	if len(secret) == 0 {
		return "", errors.New("UMLAUT_PREVIEW_URL needs UMLAUT_PREVIEW_SECRET")
	}
	if err := schema.CheckPreviewURL(v); err != nil {
		return "", fmt.Errorf("UMLAUT_PREVIEW_URL: %w", err)
	}
	return v, nil
}

// trustedProxies parses UMLAUT_TRUSTED_PROXIES, a comma-separated list of addresses whose
// forwarded client address is believed. An invalid entry stops the start.
func trustedProxies(raw string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("UMLAUT_TRUSTED_PROXIES: %q is not an IP address", part)
		}
		out = append(out, a)
	}
	return out, nil
}

// bootstrapAdmin creates the first administrator from UMLAUT_ADMIN_USERNAME and
// UMLAUT_ADMIN_PASSWORD. It runs only while no user exists; later starts ignore the
// variables, so they never overwrite stored credentials (ADR 0012).
func bootstrapAdmin(ctx context.Context, ids *identity.Service, getenv func(string) string) error {
	login, pw := getenv("UMLAUT_ADMIN_USERNAME"), getenv("UMLAUT_ADMIN_PASSWORD")
	if login == "" && pw == "" {
		return nil
	}
	if login == "" || pw == "" {
		return errors.New("UMLAUT_ADMIN_USERNAME and UMLAUT_ADMIN_PASSWORD must be set together")
	}
	if _, err := ids.Bootstrap(ctx, login, pw); err != nil && !errors.Is(err, identity.ErrAlreadyBootstrapped) {
		return fmt.Errorf("first administrator: %w", err)
	}
	return nil
}

// appliedModelStore abstracts the baseline model store shared by SQLite and DynamoDB (ADR 0071).
type appliedModelStore interface {
	AppliedModel(ctx context.Context) ([]byte, bool, error)
	SaveAppliedModel(ctx context.Context, body []byte) error
}

// gateModel refuses to start when the model has breaking changes since the last start,
// unless accept is set (ADR 0010). It returns the save of the model as the new baseline. The
// caller runs that save only once the server is built, so a start that fails keeps the old
// baseline and the next start still sees the change.
func gateModel(store appliedModelStore, model *schema.Model, data []byte, accept bool) (func() error, error) {
	ctx := context.Background()
	save := func() error { return store.SaveAppliedModel(ctx, data) }
	stored, ok, err := store.AppliedModel(ctx)
	if err != nil {
		return nil, err
	}
	if ok {
		prev, err := schema.Load(stored)
		if err != nil {
			return nil, fmt.Errorf("the stored content model cannot be read: %w", err)
		}
		var breaking []string
		for _, c := range schema.Diff(prev, model) {
			if c.Breaking {
				breaking = append(breaking, c.Message)
			}
		}
		if len(breaking) > 0 && !accept {
			return nil, fmt.Errorf("schema change refused: %s; check the data, then start again with --accept-schema-change",
				strings.Join(breaking, "; "))
		}
	}
	return save, nil
}

// minAdminTokenLength is the shortest administrator token the server accepts. A shorter token can be
// guessed with bearer requests, so the server refuses to start with one.
const minAdminTokenLength = 32

// checkAdminToken refuses an administrator token shorter than minAdminTokenLength. An empty token is
// allowed: it disables writes.
func checkAdminToken(token string) error {
	if token != "" && len(token) < minAdminTokenLength {
		return fmt.Errorf("UMLAUT_ADMIN_TOKEN must be at least %d characters, or unset to disable writes", minAdminTokenLength)
	}
	return nil
}

// runServe starts the HTTP server and blocks until it stops.
func runServe(args []string, out io.Writer) error {
	addr, handler, cleanup, err := buildServer(args, os.Getenv)
	if err != nil {
		return err
	}
	defer cleanup()
	if os.Getenv("UMLAUT_ADMIN_TOKEN") == "" {
		if _, err := fmt.Fprintln(out, "UMLAUT_ADMIN_TOKEN is not set: writes are disabled"); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "umlaut listening on %s; %s\n", addr, storeDescription(args)); err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

// storeDescription says where records are kept, for the start-up message.
func storeDescription(args []string) string {
	for i, a := range args {
		if (a == "--db" || a == "-db") && i+1 < len(args) {
			return "records are kept in SQLite at " + args[i+1]
		}
		if path, ok := strings.CutPrefix(a, "--db="); ok {
			return "records are kept in SQLite at " + path
		}
		if path, ok := strings.CutPrefix(a, "-db="); ok {
			return "records are kept in SQLite at " + path
		}
		if (a == "--dynamodb-prefix" || a == "-dynamodb-prefix") && i+1 < len(args) {
			return "records are kept in DynamoDB with prefix " + args[i+1]
		}
		if prefix, ok := strings.CutPrefix(a, "--dynamodb-prefix="); ok {
			return "records are kept in DynamoDB with prefix " + prefix
		}
		if prefix, ok := strings.CutPrefix(a, "-dynamodb-prefix="); ok {
			return "records are kept in DynamoDB with prefix " + prefix
		}
	}
	return "records are kept in memory and are lost on restart"
}

// newMedia sets up the media service from UMLAUT_MEDIA_PATH (originals go under it) and
// UMLAUT_MEDIA_MAX_BYTES.
func newMedia(getenv func(string) string, svc *content.Service) (*media.Service, error) {
	dir := getenv("UMLAUT_MEDIA_PATH")
	if dir == "" {
		dir = "media"
	}
	maxBytes := int64(defaultMaxUploadBytes)
	if raw := getenv("UMLAUT_MEDIA_MAX_BYTES"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("UMLAUT_MEDIA_MAX_BYTES must be a positive number of bytes, got %q", raw)
		}
		maxBytes = n
	}
	presets := media.DefaultPresets()
	if path := getenv("UMLAUT_MEDIA_PRESETS"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read media presets: %w", err)
		}
		if presets, err = media.LoadPresets(data); err != nil {
			return nil, fmt.Errorf("media presets %s: %w", path, err)
		}
	}
	d, err := derive.New(derive.Config{
		CacheDir:      filepath.Join(dir, "cache"),
		Presets:       presets,
		MaxConcurrent: runtime.NumCPU(),
	})
	if err != nil {
		return nil, fmt.Errorf("derivatives: %w", err)
	}
	var orig media.Store = media.DiskStore{Dir: filepath.Join(dir, "originals")}
	if bucket := getenv("UMLAUT_MEDIA_S3_BUCKET"); bucket != "" {
		s3Orig, err := newS3MediaStore(context.Background(), bucket, getenv("UMLAUT_MEDIA_S3_PREFIX"))
		if err != nil {
			return nil, err
		}
		orig = s3Orig
	}
	return media.New(svc, orig, maxBytes, media.WithDeriver(d)), nil
}
