package oidc

import (
	"errors"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func full() map[string]string {
	return map[string]string{
		EnvIssuer: "https://login.example.test", EnvClientID: "umlaut", EnvClientSecret: "s",
		EnvRedirectURL: "https://cms.example.test/admin/sso/callback",
	}
}

func TestConfigFromEnv_UnsetIsDisabledNotAnError(t *testing.T) {
	cfg, enabled, err := ConfigFromEnv(env(map[string]string{}))
	if err != nil || enabled || cfg.Issuer != "" {
		t.Fatalf("unset = %+v, %v, %v; want disabled and no error", cfg, enabled, err)
	}
}

func TestConfigFromEnv_PartialSetStopsTheStart(t *testing.T) {
	m := full()
	delete(m, EnvClientSecret)
	if _, _, err := ConfigFromEnv(env(m)); !errors.Is(err, ErrPartialConfig) {
		t.Fatalf("partial error = %v, want ErrPartialConfig", err)
	}
}

func TestConfigFromEnv_RefusesPlainHTTPExceptLoopback(t *testing.T) {
	m := full()
	m[EnvIssuer] = "http://login.example.test"
	if _, _, err := ConfigFromEnv(env(m)); err == nil {
		t.Fatal("http issuer accepted")
	}
	m[EnvIssuer] = "http://127.0.0.1:9000"
	m[EnvRedirectURL] = "http://localhost:8080/admin/sso/callback"
	if _, enabled, err := ConfigFromEnv(env(m)); err != nil || !enabled {
		t.Fatalf("loopback http rejected: enabled=%v err=%v", enabled, err)
	}
}

func TestConfigFromEnv_AutoProvisionNeedsANonAdminRole(t *testing.T) {
	m := full()
	m[EnvAutoProvision] = "true"
	if _, _, err := ConfigFromEnv(env(m)); err == nil {
		t.Fatal("auto-provision without a default role accepted")
	}
	m[EnvDefaultRole] = "admin"
	if _, _, err := ConfigFromEnv(env(m)); err == nil {
		t.Fatal("admin as default role accepted")
	}
	m[EnvDefaultRole] = "viewer"
	cfg, enabled, err := ConfigFromEnv(env(m))
	if err != nil || !enabled || !cfg.Policy.AutoProvision || cfg.Policy.DefaultRole != "viewer" {
		t.Fatalf("viewer policy = %+v, %v, %v", cfg.Policy, enabled, err)
	}
}

func TestConfigFromEnv_AutoProvisionDefaultsOff(t *testing.T) {
	cfg, enabled, err := ConfigFromEnv(env(full()))
	if err != nil || !enabled || cfg.Policy.AutoProvision {
		t.Fatalf("default policy = %+v, %v, %v; want enabled with auto-provision off", cfg.Policy, enabled, err)
	}
}

func TestConfigFromEnv_RoleWithoutCoreConfigIsAnError(t *testing.T) {
	if _, _, err := ConfigFromEnv(env(map[string]string{EnvDefaultRole: "viewer"})); err == nil {
		t.Fatal("default role without OIDC settings accepted")
	}
}
