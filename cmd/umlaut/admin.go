package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

// runAdmin runs operator commands that act on the store directly. They need --db; the
// in-memory store has nothing to operate on.
func runAdmin(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: umlaut admin reset-password --db <file> --login <login> --password-stdin | umlaut admin set-email --db <file> --login <login> --email <address>")
	}
	switch args[0] {
	case "reset-password":
		return resetPassword(args[1:], in, out)
	case "set-email":
		return setEmail(args[1:], out)
	default:
		return fmt.Errorf("unknown admin command %q", args[0])
	}
}

// setEmail sets the address an external sign-in links to (ADR 0047).
func setEmail(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("set-email", flag.ContinueOnError)
	dbPath := fs.String("db", "", "SQLite file of the store (required)")
	login := fs.String("login", "", "account to change (required)")
	email := fs.String("email", "", "address of the account (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" || *login == "" || *email == "" {
		return errors.New("--db, --login and --email are required")
	}
	if _, err := os.Stat(*dbPath); err != nil {
		return fmt.Errorf("store %s: %w", *dbPath, err)
	}
	s, err := sqlitestore.Open(*dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	err = identity.NewService(s.Identity(), identity.WithPasswordCost(appPasswordCost)).SetEmailByLogin(context.Background(), *login, *email)
	if errors.Is(err, identity.ErrNotFound) {
		return fmt.Errorf("no account %q", *login)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "e-mail set for %s\n", *login)
	return err
}

// resetPassword sets a new password from the first line of stdin, so it never appears in
// the process list or the shell history when read with `read -s`. It ends the account's
// tokens and sessions.
func resetPassword(args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	dbPath := fs.String("db", "", "SQLite file of the store (required)")
	login := fs.String("login", "", "account to reset (required)")
	fromStdin := fs.Bool("password-stdin", false, "read the new password from the first line of stdin")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" || *login == "" {
		return errors.New("--db and --login are required")
	}
	if !*fromStdin {
		return errors.New("pass --password-stdin and give the new password on stdin")
	}
	// An operator typo must not create an empty store, so the file has to exist already.
	if _, err := os.Stat(*dbPath); err != nil {
		return fmt.Errorf("store %s: %w", *dbPath, err)
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read password: %w", err)
	}
	s, err := sqlitestore.Open(*dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	err = identity.NewService(s.Identity(), identity.WithPasswordCost(appPasswordCost)).ResetPassword(context.Background(), *login, strings.TrimRight(line, "\r\n"))
	if errors.Is(err, identity.ErrNotFound) {
		return fmt.Errorf("no account %q", *login)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "password reset for %s; its tokens and sessions are ended\n", *login)
	return err
}
