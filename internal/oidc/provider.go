package oidc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// Refusals. Callers show a generic message; the reason goes to the log only.
var (
	ErrInvalidState = errors.New("sign-in state is unknown, used or expired")
	ErrInvalidNonce = errors.New("ID token nonce does not match the sign-in")
	ErrTooManyFlows = errors.New("too many sign-ins are pending; try again shortly")
)

// flowTTL bounds how long a user has to finish the provider's sign-in page.
const flowTTL = 10 * time.Minute

// maxFlows bounds memory for sign-ins that are started and never finished.
const maxFlows = 10000

// Identity is what a verified ID token says about the user.
type Identity struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
}

// Flow holds the server-side values bound to one pending OIDC sign-in (ADR 0047).
type Flow struct {
	Nonce    string    `json:"nonce"`
	Verifier string    `json:"verifier"`
	Expires  time.Time `json:"expires"`
}

// FlowStore keeps pending OIDC sign-ins between Begin and Complete. Implementations must make Take
// atomic and single-use, and be safe for concurrent callers across instances (ADR 0051).
type FlowStore interface {
	Put(ctx context.Context, state string, f Flow) error
	Take(ctx context.Context, now time.Time, state string) (Flow, error)
}

// Option customises a Provider created by New.
type Option func(*Provider)

// WithFlowStore replaces the default in-memory flow store so pending sign-ins survive across
// multiple processes or Lambda instances. Passing nil keeps the default store.
func WithFlowStore(s FlowStore) Option {
	return func(p *Provider) {
		if s != nil {
			p.flows = s
		}
	}
}

// Provider runs the authorisation code flow with PKCE (S256), a server-side state and nonce, and verified
// ID tokens (ADR 0047). Discovery is lazy: a provider that is down blocks SSO only, not the server.
type Provider struct {
	cfg    Config
	now    func() time.Time
	client func(context.Context) context.Context

	mu    sync.Mutex
	prov  *gooidc.Provider
	flows FlowStore
}

// New returns a provider for cfg. It makes no network call.
func New(cfg Config, opts ...Option) *Provider {
	p := &Provider{
		cfg:    cfg,
		now:    time.Now,
		client: func(ctx context.Context) context.Context { return ctx },
	}
	mem := newFlowStore()
	mem.now = func() time.Time { return p.now() }
	p.flows = mem
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Policy returns how external sign-ins create accounts.
func (p *Provider) Policy() identity.SSOPolicy { return p.cfg.Policy }

// ensure runs discovery once it succeeds. A failure is retried on the next call.
// The network call runs without holding p.mu so a slow provider cannot block other callers.
func (p *Provider) ensure(ctx context.Context) (*gooidc.Provider, error) {
	p.mu.Lock()
	prov := p.prov
	p.mu.Unlock()
	if prov != nil {
		return prov, nil
	}
	prov, err := gooidc.NewProvider(p.client(ctx), p.cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("discover %s: %w", p.cfg.Issuer, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prov == nil {
		p.prov = prov
	}
	return p.prov, nil
}

func (p *Provider) oauth(prov *gooidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     p.cfg.ClientID,
		ClientSecret: p.cfg.ClientSecret,
		RedirectURL:  p.cfg.RedirectURL,
		Endpoint:     prov.Endpoint(),
		Scopes:       []string{gooidc.ScopeOpenID, "email"},
	}
}

// Begin starts a sign-in and returns the provider's authorisation URL.
func (p *Provider) Begin(ctx context.Context) (string, error) {
	prov, err := p.ensure(ctx)
	if err != nil {
		return "", err
	}
	state, err := randomString()
	if err != nil {
		return "", err
	}
	nonce, err := randomString()
	if err != nil {
		return "", err
	}
	verifier := oauth2.GenerateVerifier()
	f := Flow{Nonce: nonce, Verifier: verifier, Expires: p.now().Add(flowTTL)}
	if err := p.flows.Put(ctx, state, f); err != nil {
		return "", err
	}
	return p.oauth(prov).AuthCodeURL(state,
		oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("nonce", nonce),
	), nil
}

// Complete finishes a sign-in: it takes the state (single use), exchanges the code, and verifies the ID
// token's signature, issuer, audience, expiry and nonce.
func (p *Provider) Complete(ctx context.Context, state, code string) (Identity, error) {
	f, err := p.flows.Take(ctx, p.now(), state)
	if err != nil {
		return Identity{}, err
	}
	prov, err := p.ensure(ctx)
	if err != nil {
		return Identity{}, err
	}
	tok, err := p.oauth(prov).Exchange(p.client(ctx), code, oauth2.VerifierOption(f.Verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange code: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("token response has no ID token")
	}
	verifier := prov.Verifier(&gooidc.Config{ClientID: p.cfg.ClientID, Now: p.now})
	idTok, err := verifier.Verify(p.client(ctx), raw)
	if err != nil {
		return Identity{}, fmt.Errorf("verify ID token: %w", err)
	}
	if idTok.Nonce != f.Nonce {
		return Identity{}, ErrInvalidNonce
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
	}
	if err := idTok.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("read claims: %w", err)
	}
	return Identity{
		Issuer:        idTok.Issuer,
		Subject:       idTok.Subject,
		Email:         claims.Email,
		EmailVerified: verified(claims.EmailVerified),
	}, nil
}

// verified accepts the boolean some providers send and the string others send.
func verified(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		b, err := strconv.ParseBool(t)
		return err == nil && b
	}
	return false
}

// flowStore holds pending sign-ins in process memory. A state is taken once and never reused.
type flowStore struct {
	mu    sync.Mutex
	now   func() time.Time
	flows map[string]Flow
}

func newFlowStore() *flowStore {
	return &flowStore{now: time.Now, flows: map[string]Flow{}}
}

var _ FlowStore = (*flowStore)(nil)

func (s *flowStore) Put(_ context.Context, state string, f Flow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, v := range s.flows {
		if now.After(v.Expires) {
			delete(s.flows, k)
		}
	}
	if len(s.flows) >= maxFlows {
		return ErrTooManyFlows
	}
	if f.Expires.IsZero() {
		f.Expires = now.Add(flowTTL)
	}
	s.flows[state] = f
	return nil
}

func (s *flowStore) Take(_ context.Context, now time.Time, state string) (Flow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.flows[state]
	delete(s.flows, state)
	if !ok || now.After(f.Expires) {
		return Flow{}, ErrInvalidState
	}
	return f, nil
}

func randomString() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
