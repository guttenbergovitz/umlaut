// Command umlaut is the entry point for the umlaut binary.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

// version is set at build time with -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// run parses args and writes the result to out. It returns an error for
// anything it does not handle, so the caller decides how to exit.
func run(args []string, out io.Writer) error {
	if len(args) > 0 && args[0] == "serve" {
		return runServe(args[1:], out)
	}
	if len(args) > 0 && args[0] == "admin" {
		return runAdmin(args[1:], os.Stdin, out)
	}
	if len(args) > 0 && args[0] == "worker" {
		return runWorker(args[1:], os.Getenv, out)
	}
	if len(args) > 0 && args[0] == "schema" {
		return runSchema(args[1:], os.Getenv, out)
	}
	fs := flag.NewFlagSet("umlaut", flag.ContinueOnError)
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintf(out, "umlaut %s\n", version)
		return err
	}
	return fmt.Errorf("unknown command; try --version, serve, worker schedules or schema apply/reconcile")
}
