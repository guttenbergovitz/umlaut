package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

const (
	firstPassword  = "the first long passphrase"
	secondPassword = "a different long passphrase"
)

func envWith(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func startWithDB(t *testing.T, db string, vars map[string]string) (http.Handler, func()) {
	t.Helper()
	_, h, cleanup, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml", "--db", db}, envWith(vars))
	if err != nil {
		t.Fatalf("buildServer: %v", err)
	}
	return h, cleanup
}

// adminSignIn tries the first administrator's login with pw and returns the status.
func adminSignIn(h http.Handler, pw string) int {
	req := httptest.NewRequestWithContext(context.Background(), "POST", "/api/v1/auth/token",
		strings.NewReader(`{"login":"root","password":"`+pw+`"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestServe_BootstrapsTheFirstAdminFromTheEnvironment(t *testing.T) {
	db := filepath.Join(t.TempDir(), "u.db")
	h, cleanup := startWithDB(t, db, map[string]string{
		"UMLAUT_ADMIN_USERNAME": "root", "UMLAUT_ADMIN_PASSWORD": firstPassword,
	})
	defer cleanup()
	if got := adminSignIn(h, firstPassword); got != http.StatusCreated {
		t.Fatalf("first administrator sign-in = %d, want 201", got)
	}
}

func TestServe_BootstrapRunsOnlyOnTheEmptyStore(t *testing.T) {
	db := filepath.Join(t.TempDir(), "u.db")
	_, cleanup := startWithDB(t, db, map[string]string{
		"UMLAUT_ADMIN_USERNAME": "root", "UMLAUT_ADMIN_PASSWORD": firstPassword,
	})
	cleanup()
	// A later start with another password must not overwrite the account.
	h, cleanup2 := startWithDB(t, db, map[string]string{
		"UMLAUT_ADMIN_USERNAME": "root", "UMLAUT_ADMIN_PASSWORD": secondPassword,
	})
	defer cleanup2()
	if got := adminSignIn(h, secondPassword); got == http.StatusCreated {
		t.Fatal("the environment password replaced the stored one")
	}
	if got := adminSignIn(h, firstPassword); got != http.StatusCreated {
		t.Fatalf("original password after restart = %d, want 201", got)
	}
}

func TestServe_RefusesAHalfConfiguredAdmin(t *testing.T) {
	db := filepath.Join(t.TempDir(), "u.db")
	_, _, cleanup, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml", "--db", db},
		envWith(map[string]string{"UMLAUT_ADMIN_USERNAME": "root"}))
	if cleanup != nil {
		cleanup()
	}
	if err == nil {
		t.Fatal("a username without a password started the server")
	}
}

func TestServe_WithoutCredentialsNobodyCanSignIn(t *testing.T) {
	db := filepath.Join(t.TempDir(), "u.db")
	h, cleanup := startWithDB(t, db, map[string]string{})
	defer cleanup()
	if got := adminSignIn(h, firstPassword); got != http.StatusUnauthorized {
		t.Fatalf("sign-in with no accounts = %d, want 401", got)
	}
}

func TestServe_RefusesAnInvalidTrustedProxyAddress(t *testing.T) {
	db := filepath.Join(t.TempDir(), "u.db")
	_, _, cleanup, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml", "--db", db},
		envWith(map[string]string{"UMLAUT_TRUSTED_PROXIES": "10.0.0.1, not-an-address"}))
	if cleanup != nil {
		cleanup()
	}
	if err == nil {
		t.Fatal("an invalid trusted proxy address started the server")
	}
}
