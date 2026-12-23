package main

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuild_WritesHomeTypeAndRecordPages(t *testing.T) {
	out := t.TempDir()
	if err := Build("testdata/snapshot", out); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"index.html", "articles/index.html", "articles/a1.html", "articles/a2.html", "authors/index.html"} {
		if _, err := os.Stat(filepath.Join(out, rel)); err != nil {
			t.Errorf("missing page %s: %v", rel, err)
		}
	}
	home := read(t, filepath.Join(out, "index.html"))
	if !strings.Contains(home, `href="articles/index.html">articles</a> (2)`) {
		t.Errorf("home page does not list articles with its count:\n%s", home)
	}
}

func TestBuild_EscapesRecordData(t *testing.T) {
	out := t.TempDir()
	if err := Build("testdata/snapshot", out); err != nil {
		t.Fatal(err)
	}
	page := read(t, filepath.Join(out, "articles", "a1.html"))
	if strings.Contains(page, "<b>Hi</b>") {
		t.Fatal("record title was not escaped")
	}
	if !strings.Contains(page, "&lt;b&gt;Hi&lt;/b&gt; &amp; co") {
		t.Errorf("escaped title missing:\n%s", page)
	}
	if !strings.Contains(page, "<dd>4.5</dd>") || !strings.Contains(page, "<dd>true</dd>") {
		t.Errorf("number and boolean fields not shown:\n%s", page)
	}
	if !strings.Contains(html.UnescapeString(page), `["x","y"]`) {
		t.Errorf("nested value not shown as JSON:\n%s", page)
	}
}

func TestBuild_RefusesNamesThatLeaveTheSite(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"types":["../evil"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Build(dir, t.TempDir()); err == nil {
		t.Fatal("Build accepted a type name that leaves the site")
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
