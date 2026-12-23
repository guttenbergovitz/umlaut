package oidc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const testClientID = "umlaut"

// fakeIdP is a minimal OpenID provider: discovery, JWKS and a token endpoint that enforces PKCE.
type fakeIdP struct {
	t        *testing.T
	srv      *httptest.Server
	key      *rsa.PrivateKey
	mu       sync.Mutex
	clientID string
	// next is the claim set the token endpoint signs for the next code.
	next  map[string]any
	nonce string
	aud   string
	chal  string
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{t: t, key: key, clientID: testClientID, aud: testClientID}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                f.srv.URL,
			"authorization_endpoint":                f.srv.URL + "/authorize",
			"token_endpoint":                        f.srv.URL + "/token",
			"jwks_uri":                              f.srv.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", f.token)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// expect sets what the next token exchange must match and what it signs.
func (f *fakeIdP) expect(challenge, nonce string, claims map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chal, f.nonce, f.next = challenge, nonce, claims
}

func (f *fakeIdP) token(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != f.chal {
		http.Error(w, `{"error":"invalid_grant","error_description":"PKCE verifier mismatch"}`, http.StatusBadRequest)
		return
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: f.key}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	std := jwt.Claims{Issuer: f.srv.URL, Subject: stringOf(f.next["sub"]), Audience: jwt.Audience{f.aud},
		Expiry: jwt.NewNumericDate(time.Now().Add(time.Hour)), IssuedAt: jwt.NewNumericDate(time.Now())}
	extra := map[string]any{"nonce": f.nonce, "email": f.next["email"], "email_verified": f.next["email_verified"]}
	raw, err := jwt.Signed(signer).Claims(std).Claims(extra).Serialize()
	if err != nil {
		f.t.Fatal(err)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": raw})
}

func stringOf(v any) string {
	s, _ := v.(string)
	return s
}

// startFlow runs Begin and returns the state, nonce and PKCE challenge from the authorisation URL.
func startFlow(t *testing.T, p *Provider) (state, nonce, challenge string) {
	t.Helper()
	raw, err := p.Begin(context.Background())
	if err != nil {
		t.Fatalf("Begin error = %v", err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	return q.Get("state"), q.Get("nonce"), q.Get("code_challenge")
}

func providerFor(t *testing.T, f *fakeIdP) *Provider {
	t.Helper()
	cfg := Config{Issuer: f.srv.URL, ClientID: testClientID, ClientSecret: "secret", RedirectURL: "http://127.0.0.1:8080/admin/sso/callback"}
	return New(cfg)
}

func TestComplete_VerifiedIdentityIsReturned(t *testing.T) {
	f := newFakeIdP(t)
	p := providerFor(t, f)
	state, nonce, chal := startFlow(t, p)
	f.expect(chal, nonce, map[string]any{"sub": "s-1", "email": "ann@example.test", "email_verified": true})
	got, err := p.Complete(context.Background(), state, "code-1")
	if err != nil {
		t.Fatalf("Complete error = %v", err)
	}
	if got.Subject != "s-1" || got.Email != "ann@example.test" || !got.EmailVerified || got.Issuer != f.srv.URL {
		t.Fatalf("identity = %+v", got)
	}
}

func TestComplete_StringEmailVerifiedIsAccepted(t *testing.T) {
	f := newFakeIdP(t)
	p := providerFor(t, f)
	state, nonce, chal := startFlow(t, p)
	f.expect(chal, nonce, map[string]any{"sub": "s-1", "email": "ann@example.test", "email_verified": "true"})
	got, err := p.Complete(context.Background(), state, "code-1")
	if err != nil || !got.EmailVerified {
		t.Fatalf("identity = %+v, %v; want verified", got, err)
	}
}

func TestComplete_StateIsSingleUseAndExpires(t *testing.T) {
	f := newFakeIdP(t)
	p := providerFor(t, f)
	state, nonce, chal := startFlow(t, p)
	f.expect(chal, nonce, map[string]any{"sub": "s-1", "email": "a@example.test", "email_verified": true})
	if _, err := p.Complete(context.Background(), state, "c"); err != nil {
		t.Fatalf("first Complete error = %v", err)
	}
	if _, err := p.Complete(context.Background(), state, "c"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("replayed state error = %v, want ErrInvalidState", err)
	}
	if _, err := p.Complete(context.Background(), "never-issued", "c"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("unknown state error = %v, want ErrInvalidState", err)
	}
	state, nonce, chal = startFlow(t, p)
	f.expect(chal, nonce, map[string]any{"sub": "s-1", "email": "a@example.test", "email_verified": true})
	p.now = func() time.Time { return time.Now().Add(flowTTL + time.Minute) }
	if _, err := p.Complete(context.Background(), state, "c"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("expired state error = %v, want ErrInvalidState", err)
	}
}

func TestComplete_NonceMismatchIsRefused(t *testing.T) {
	f := newFakeIdP(t)
	p := providerFor(t, f)
	state, _, chal := startFlow(t, p)
	f.expect(chal, "some-other-nonce", map[string]any{"sub": "s-1", "email": "a@example.test", "email_verified": true})
	if _, err := p.Complete(context.Background(), state, "c"); !errors.Is(err, ErrInvalidNonce) {
		t.Fatalf("nonce error = %v, want ErrInvalidNonce", err)
	}
}

func TestComplete_WrongAudienceIsRefused(t *testing.T) {
	f := newFakeIdP(t)
	p := providerFor(t, f)
	state, nonce, chal := startFlow(t, p)
	f.mu.Lock()
	f.aud = "another-client"
	f.mu.Unlock()
	f.expect(chal, nonce, map[string]any{"sub": "s-1", "email": "a@example.test", "email_verified": true})
	if _, err := p.Complete(context.Background(), state, "c"); err == nil || !strings.Contains(err.Error(), "verify ID token") {
		t.Fatalf("audience error = %v, want ID token verification failure", err)
	}
}

func TestComplete_WrongPKCEVerifierIsRefused(t *testing.T) {
	f := newFakeIdP(t)
	p := providerFor(t, f)
	state, nonce, _ := startFlow(t, p)
	// The provider expects a different challenge than the one this flow sent.
	f.expect("not-the-challenge", nonce, map[string]any{"sub": "s-1", "email": "a@example.test", "email_verified": true})
	if _, err := p.Complete(context.Background(), state, "c"); err == nil || !strings.Contains(err.Error(), "exchange code") {
		t.Fatalf("PKCE error = %v, want exchange failure", err)
	}
}

func TestBegin_DiscoveryFailureIsRetried(t *testing.T) {
	var mu sync.Mutex
	down := true
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if down {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": srv.URL, "authorization_endpoint": srv.URL + "/a", "token_endpoint": srv.URL + "/t", "jwks_uri": srv.URL + "/j"})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := New(Config{Issuer: srv.URL, ClientID: "c", ClientSecret: "s", RedirectURL: "http://127.0.0.1/cb"})
	if _, err := p.Begin(context.Background()); err == nil {
		t.Fatal("Begin succeeded while the provider was down")
	}
	mu.Lock()
	down = false
	mu.Unlock()
	if _, err := p.Begin(context.Background()); err != nil {
		t.Fatalf("Begin after recovery error = %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEnsure_DoesNotHoldLockDuringDiscovery(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	const issuer = "https://idp.example.test"
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		body := `{"issuer":"` + issuer + `","authorization_endpoint":"` + issuer + `/a","token_endpoint":"` + issuer + `/t","jwks_uri":"` + issuer + `/j"}`
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "application/json")
		_, _ = rec.WriteString(body)
		return rec.Result(), nil
	})

	p := New(Config{Issuer: issuer, ClientID: "c", ClientSecret: "s", RedirectURL: "http://127.0.0.1/cb"})
	p.client = func(ctx context.Context) context.Context {
		return gooidc.ClientContext(ctx, &http.Client{Transport: rt})
	}
	done := make(chan error, 1)
	go func() {
		_, err := p.ensure(context.Background())
		done <- err
	}()

	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("ensure returned before discovery request: %v", err)
	}
	locked := p.mu.TryLock()
	if locked {
		p.mu.Unlock()
	}
	close(release)

	if err := <-done; err != nil {
		t.Fatalf("ensure error = %v", err)
	}
	if !locked {
		t.Fatal("p.mu was held while waiting for OIDC discovery HTTP call")
	}
}

func TestWithFlowStore_SharesStateAcrossProviders(t *testing.T) {
	const issuer = "https://idp.example.test"
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"issuer":"` + issuer + `","authorization_endpoint":"` + issuer + `/a","token_endpoint":"` + issuer + `/t","jwks_uri":"` + issuer + `/j"}`
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "application/json")
		_, _ = rec.WriteString(body)
		return rec.Result(), nil
	})
	shared := newFlowStore()
	cfg := Config{Issuer: issuer, ClientID: "c", ClientSecret: "s", RedirectURL: "http://127.0.0.1/cb"}
	newProv := func() *Provider {
		p := New(cfg, WithFlowStore(shared))
		p.client = func(ctx context.Context) context.Context {
			return gooidc.ClientContext(ctx, &http.Client{Transport: rt})
		}
		return p
	}

	p1, p2 := newProv(), newProv()
	rawURL, err := p1.Begin(context.Background())
	if err != nil {
		t.Fatalf("p1.Begin error = %v", err)
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	state := u.Query().Get("state")
	if state == "" {
		t.Fatal("missing state in authorisation URL")
	}
	got, err := p2.flows.Take(context.Background(), time.Now(), state)
	if err != nil {
		t.Fatalf("p2 Take error = %v", err)
	}
	if got.Nonce != u.Query().Get("nonce") || got.Verifier == "" {
		t.Fatalf("shared flow = %+v", got)
	}
	if _, err := p1.flows.Take(context.Background(), time.Now(), state); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("replayed Take error = %v, want ErrInvalidState", err)
	}
}
