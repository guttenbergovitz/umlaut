package main

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

func bootstrapDB(t *testing.T, path string) {
	t.Helper()
	s, err := sqlitestore.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := identitytest.Service(s.Identity()).Bootstrap(context.Background(), "root", "initial passphrase"); err != nil {
		t.Fatal(err)
	}
}

func signIn(t *testing.T, path, login, pw string) error {
	t.Helper()
	s, err := sqlitestore.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	_, err = identitytest.Service(s.Identity()).SignIn(context.Background(), login, pw)
	return err
}

func TestAdminResetPassword_SetsThePasswordInTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "umlaut.db")
	bootstrapDB(t, path)
	in := strings.NewReader("a brand new passphrase\n")
	if err := runAdmin([]string{"reset-password", "--db", path, "--login", "root", "--password-stdin"}, in, io.Discard); err != nil {
		t.Fatalf("reset-password = %v", err)
	}
	if err := signIn(t, path, "root", "a brand new passphrase"); err != nil {
		t.Fatalf("new password refused after restart: %v", err)
	}
	if err := signIn(t, path, "root", "initial passphrase"); err == nil {
		t.Fatal("old password still accepted")
	}
}

func TestAdminResetPassword_NeedsItsInputs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "umlaut.db")
	bootstrapDB(t, path)
	cases := map[string][]string{
		"no db":          {"reset-password", "--login", "root", "--password-stdin"},
		"no login":       {"reset-password", "--db", path, "--password-stdin"},
		"no stdin flag":  {"reset-password", "--db", path, "--login", "root"},
		"unknown login":  {"reset-password", "--db", path, "--login", "nobody", "--password-stdin"},
		"unknown action": {"nope"},
	}
	for name, args := range cases {
		in := strings.NewReader("a brand new passphrase\n")
		if err := runAdmin(args, in, io.Discard); err == nil {
			t.Fatalf("%s: no error", name)
		}
	}
	in := strings.NewReader("short\n")
	if err := runAdmin([]string{"reset-password", "--db", path, "--login", "root", "--password-stdin"}, in, io.Discard); err == nil {
		t.Fatal("weak password accepted")
	}
}

func TestAdminSetEmail_StoresTheAddressForSSO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "umlaut.db")
	bootstrapDB(t, path)
	var out strings.Builder
	if err := runAdmin([]string{"set-email", "--db", path, "--login", "root", "--email", "Root@Example.TEST"}, nil, &out); err != nil {
		t.Fatalf("set-email = %v", err)
	}
	if !strings.Contains(out.String(), "e-mail set for root") {
		t.Fatalf("output = %q", out.String())
	}
	if err := runAdmin([]string{"set-email", "--db", path, "--login", "nobody", "--email", "x@example.test"}, nil, io.Discard); err == nil {
		t.Fatal("unknown login accepted")
	}
	if err := runAdmin([]string{"set-email", "--db", path, "--login", "root", "--email", "not-an-address"}, nil, io.Discard); err == nil {
		t.Fatal("invalid address accepted")
	}
}
