package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/httpapi"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

// buildServer reads the serve flags and the environment, loads the content model, opens
// the store, and returns the listen address, the handler, and a function that releases the
// store. It does not start listening, so the configuration can be tested.
func buildServer(args []string, getenv func(string) string) (string, http.Handler, func(), error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	schemaPath := fs.String("schema", "", "path to the content model YAML (required)")
	addr := fs.String("addr", "127.0.0.1:3000", "address to listen on")
	dbPath := fs.String("db", "", "SQLite file for durable storage; empty keeps records in memory")
	if err := fs.Parse(args); err != nil {
		return "", nil, nil, err
	}
	if *schemaPath == "" {
		return "", nil, nil, errors.New("serve: --schema is required")
	}
	data, err := os.ReadFile(*schemaPath)
	if err != nil {
		return "", nil, nil, fmt.Errorf("read schema: %w", err)
	}
	model, err := schema.Load(data)
	if err != nil {
		return "", nil, nil, fmt.Errorf("schema %s: %w", *schemaPath, err)
	}

	var repo content.Repository = content.NewMemoryRepository()
	cleanup := func() {}
	if *dbPath != "" {
		store, err := sqlitestore.Open(*dbPath)
		if err != nil {
			return "", nil, nil, fmt.Errorf("open database: %w", err)
		}
		repo = store
		cleanup = func() { _ = store.Close() }
	}
	svc := content.NewService(model, repo)
	return *addr, httpapi.NewHandler(svc, getenv("UMLAUT_ADMIN_TOKEN")), cleanup, nil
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
	}
	return "records are kept in memory and are lost on restart"
}
