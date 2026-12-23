package snapshot_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

func TestSnapshot_EmitsLLMsTxtAndMarkdownAndDeletesOnUnpublish(t *testing.T) {
	dir := t.TempDir()
	sink := snapshot.DirSink{Dir: dir}
	svc := service(t, sink)
	ts := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return ts })
	ctx := context.Background()

	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Static Guide"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}

	llms, err := os.ReadFile(filepath.Join(dir, "llms.txt"))
	if err != nil {
		t.Fatalf("read llms.txt: %v", err)
	}
	if !strings.Contains(string(llms), "articles/index.json") {
		t.Fatalf("llms.txt = %q, want articles/index.json link", string(llms))
	}

	mdPath := filepath.Join(dir, "articles", rec.ID+".md")
	md, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read record markdown: %v", err)
	}
	mdStr := string(md)
	if !strings.Contains(mdStr, "# Static Guide") || !strings.Contains(mdStr, `first_published_at: "2026-12-23T22:00:00Z"`) {
		t.Fatalf("record markdown = %q", mdStr)
	}

	if _, err = svc.Unpublish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(mdPath); !os.IsNotExist(err) {
		t.Fatalf("markdown file still exists after unpublish: %v", err)
	}
}
