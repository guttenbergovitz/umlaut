package main

import (
	"bytes"
	"io"
	"testing"
)

func TestVersionFlagPrintsVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"--version"}, &out); err != nil {
		t.Fatalf("run(--version) returned error: %v", err)
	}
	if got, want := out.String(), "umlaut dev\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestNoArgumentsIsAnError(t *testing.T) {
	if err := run(nil, io.Discard); err == nil {
		t.Fatal("run(nil) returned nil error, want an error")
	}
}

func TestUnknownFlagIsAnError(t *testing.T) {
	if err := run([]string{"--nope"}, io.Discard); err == nil {
		t.Fatal("run(--nope) returned nil error, want an error")
	}
}
