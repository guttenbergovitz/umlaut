package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/httpapi"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// buildServer reads the serve flags and the environment, loads the content model, and
// returns the listen address and the handler. It does not start listening, so the
// configuration can be tested.
func buildServer(args []string, getenv func(string) string) (string, http.Handler, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	schemaPath := fs.String("schema", "", "path to the content model YAML (required)")
	addr := fs.String("addr", "127.0.0.1:3000", "address to listen on")
	if err := fs.Parse(args); err != nil {
		return "", nil, err
	}
	if *schemaPath == "" {
		return "", nil, errors.New("serve: --schema is required")
	}
	data, err := os.ReadFile(*schemaPath)
	if err != nil {
		return "", nil, fmt.Errorf("read schema: %w", err)
	}
	model, err := schema.Load(data)
	if err != nil {
		return "", nil, fmt.Errorf("schema %s: %w", *schemaPath, err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return *addr, httpapi.NewHandler(svc, getenv("UMLAUT_ADMIN_TOKEN")), nil
}

// runServe starts the HTTP server and blocks until it stops.
func runServe(args []string, out io.Writer) error {
	addr, handler, err := buildServer(args, os.Getenv)
	if err != nil {
		return err
	}
	if os.Getenv("UMLAUT_ADMIN_TOKEN") == "" {
		if _, err := fmt.Fprintln(out, "UMLAUT_ADMIN_TOKEN is not set: writes are disabled"); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "umlaut listening on %s; the store is in memory and is lost on restart\n", addr); err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}
