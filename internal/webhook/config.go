// Package webhook delivers signed change-notification signals to configured receivers and keeps
// a bounded, redacted delivery history (ADR 0035, ADR 0074).
package webhook

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// Event names emitted by the public-change seam (ADR 0074).
const (
	EventPublished   = content.ChangePublished
	EventUnpublished = content.ChangeUnpublished
	EventRemoved     = content.ChangeRemoved
)

var (
	namePattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	envNamePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

var knownEvents = map[string]bool{
	EventPublished:   true,
	EventUnpublished: true,
	EventRemoved:     true,
}

// Target is one configured receiver. Secret holds the resolved HMAC secret in process memory and is
// never written to history, logs or SQS messages.
type Target struct {
	Name   string
	URL    string
	Secret string
	// Events filters event names; empty means all three public-change events.
	Events []string
	// Types filters collection names; empty means every collection.
	Types []string
}

// Set is an immutable list of validated webhook targets.
type Set struct {
	targets []Target
	byName  map[string]Target
}

// NewSet validates targets and returns a Set. Each name is unique, URL is https (or http on a loopback
// host), Secret is non-empty and event filters name only public-change events.
func NewSet(targets []Target) (*Set, error) {
	if len(targets) == 0 {
		return nil, errors.New("webhooks: configuration declares no webhooks")
	}
	s := &Set{targets: make([]Target, 0, len(targets)), byName: make(map[string]Target, len(targets))}
	for _, t := range targets {
		if err := validateTarget(t); err != nil {
			return nil, err
		}
		if _, dup := s.byName[t.Name]; dup {
			return nil, fmt.Errorf("webhooks: duplicate webhook name %q", t.Name)
		}
		copied := t
		copied.Events = append([]string(nil), t.Events...)
		copied.Types = append([]string(nil), t.Types...)
		s.targets = append(s.targets, copied)
		s.byName[copied.Name] = copied
	}
	return s, nil
}

type rawTarget struct {
	Name      string   `yaml:"name"`
	URL       string   `yaml:"url"`
	Secret    string   `yaml:"secret"`
	SecretEnv string   `yaml:"secret_env"`
	Events    []string `yaml:"events"`
	Types     []string `yaml:"types"`
}

// Load parses a webhooks YAML document and resolves each secret_env through getenv (nil uses os.Getenv).
func Load(data []byte, getenv func(string) string) (*Set, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var file struct {
		Webhooks []rawTarget `yaml:"webhooks"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("parse webhooks: %w", err)
	}
	if len(file.Webhooks) == 0 {
		return nil, errors.New("webhooks: file declares no webhooks")
	}
	out := make([]Target, 0, len(file.Webhooks))
	for _, raw := range file.Webhooks {
		switch {
		case raw.Secret != "" && raw.SecretEnv != "":
			return nil, fmt.Errorf("webhook %q: set only one of secret and secret_env", raw.Name)
		case raw.Secret == "" && raw.SecretEnv == "":
			return nil, fmt.Errorf("webhook %q: set secret or secret_env", raw.Name)
		case raw.SecretEnv != "" && !envNamePattern.MatchString(raw.SecretEnv):
			return nil, fmt.Errorf("webhook %q: secret_env %q is not a valid environment variable name", raw.Name, raw.SecretEnv)
		}
		secret := raw.Secret
		if raw.SecretEnv != "" {
			secret = getenv(raw.SecretEnv)
			if secret == "" {
				return nil, fmt.Errorf("webhook %q: environment variable %s is empty or unset", raw.Name, raw.SecretEnv)
			}
		}
		out = append(out, Target{Name: raw.Name, URL: raw.URL, Secret: secret, Events: raw.Events, Types: raw.Types})
	}
	return NewSet(out)
}

func validateTarget(t Target) error {
	if !namePattern.MatchString(t.Name) || len(t.Name) > 64 {
		return fmt.Errorf("webhooks: invalid webhook name %q", t.Name)
	}
	u, err := url.Parse(t.URL)
	if err != nil || u.Host == "" || u.User != nil {
		return fmt.Errorf("webhook %q: invalid URL (no userinfo allowed)", t.Name)
	}
	isLoopback := func(h string) bool {
		return h == "localhost" || net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback()
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopback(u.Hostname())) {
		return fmt.Errorf("webhook %q: URL must use https (http allowed only on loopback)", t.Name)
	}
	if t.Secret == "" {
		return fmt.Errorf("webhook %q: HMAC secret is empty", t.Name)
	}
	if t.Events != nil && len(t.Events) == 0 {
		return fmt.Errorf("webhook %q: events cannot be an empty list", t.Name)
	}
	for _, ev := range t.Events {
		if !knownEvents[ev] {
			return fmt.Errorf("webhook %q: unknown event %q", t.Name, ev)
		}
	}
	for _, typ := range t.Types {
		if strings.TrimSpace(typ) == "" {
			return fmt.Errorf("webhook %q: types entries must be non-empty collection names", t.Name)
		}
	}
	return nil
}

// Get returns the target with the given configuration name.
func (s *Set) Get(name string) (Target, bool) {
	if s == nil {
		return Target{}, false
	}
	t, ok := s.byName[name]
	return t, ok
}

// TargetsFor returns the receivers interested in this public change.
func (s *Set) TargetsFor(ev content.PublicChange) []Target {
	if s == nil {
		return nil
	}
	var out []Target
	for _, t := range s.targets {
		if len(t.Events) > 0 && !containsString(t.Events, ev.Event) {
			continue
		}
		if len(t.Types) > 0 && !containsString(t.Types, ev.Type) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
