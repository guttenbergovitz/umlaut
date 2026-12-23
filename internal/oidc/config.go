// Package oidc signs editors in through an external OpenID Connect provider (ADR 0047). It is optional:
// without configuration nothing here runs, and the local sign-in keeps working.
package oidc

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// Environment names (ADR 0047).
const (
	EnvIssuer        = "UMLAUT_OIDC_ISSUER_URL"
	EnvClientID      = "UMLAUT_OIDC_CLIENT_ID"
	EnvClientSecret  = "UMLAUT_OIDC_CLIENT_SECRET"
	EnvRedirectURL   = "UMLAUT_OIDC_REDIRECT_URL"
	EnvAutoProvision = "UMLAUT_OIDC_AUTO_PROVISION"
	EnvDefaultRole   = "UMLAUT_OIDC_DEFAULT_ROLE"
)

// Config is a validated provider configuration.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Policy       identity.SSOPolicy
}

// ErrPartialConfig means some, but not all, of the required variables are set.
var ErrPartialConfig = errors.New("OIDC needs issuer, client ID, client secret and redirect URL together")

// ConfigFromEnv reads the OIDC variables through getenv. It returns enabled=false when none of the
// required variables is set. A partial set is an error, so the server does not start half-configured.
func ConfigFromEnv(getenv func(string) string) (cfg Config, enabled bool, err error) {
	cfg = Config{
		Issuer:       strings.TrimSpace(getenv(EnvIssuer)),
		ClientID:     strings.TrimSpace(getenv(EnvClientID)),
		ClientSecret: getenv(EnvClientSecret),
		RedirectURL:  strings.TrimSpace(getenv(EnvRedirectURL)),
	}
	required := []string{cfg.Issuer, cfg.ClientID, cfg.ClientSecret, cfg.RedirectURL}
	set := 0
	for _, v := range required {
		if v != "" {
			set++
		}
	}
	if set == 0 {
		if getenv(EnvAutoProvision) != "" || getenv(EnvDefaultRole) != "" {
			return Config{}, false, fmt.Errorf("%s and %s need the OIDC settings above", EnvAutoProvision, EnvDefaultRole)
		}
		return Config{}, false, nil
	}
	if set != len(required) {
		return Config{}, false, ErrPartialConfig
	}
	for _, u := range []struct{ name, value string }{{EnvIssuer, cfg.Issuer}, {EnvRedirectURL, cfg.RedirectURL}} {
		if err := checkURL(u.name, u.value); err != nil {
			return Config{}, false, err
		}
	}
	switch strings.ToLower(strings.TrimSpace(getenv(EnvAutoProvision))) {
	case "", "false":
	case "true":
		cfg.Policy.AutoProvision = true
	default:
		return Config{}, false, fmt.Errorf("%s must be true or false", EnvAutoProvision)
	}
	cfg.Policy.DefaultRole = strings.TrimSpace(getenv(EnvDefaultRole))
	if cfg.Policy.AutoProvision {
		if cfg.Policy.DefaultRole == "" {
			return Config{}, false, fmt.Errorf("%s is required when %s is true", EnvDefaultRole, EnvAutoProvision)
		}
		if cfg.Policy.DefaultRole == "admin" {
			return Config{}, false, fmt.Errorf("%s cannot be admin: administrators are created by hand", EnvDefaultRole)
		}
	}
	return cfg, true, nil
}

// checkURL requires https, except for loopback hosts used in development.
func checkURL(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%s must be an absolute URL", name)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		switch u.Hostname() {
		case "localhost", "127.0.0.1", "::1":
			return nil
		}
	}
	return fmt.Errorf("%s must use https (http is allowed for localhost only)", name)
}
