package admin_test

import (
	"context"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

func TestDashboard_ListsRecentChangesNewestFirst(t *testing.T) {
	e := newRelationsEnv(t)
	ctx := content.WithActor(context.Background(), "mara")
	for _, name := range []string{"Older Author", "Newer Author"} {
		if _, err := e.svc.Create(ctx, "authors", map[string]any{"name": name}); err != nil {
			t.Fatal(err)
		}
	}
	gone := makeAuthor(t, e, "Trashed Author")
	if _, err := e.svc.Trash(ctx, "authors", gone); err != nil {
		t.Fatal(err)
	}
	page := e.do(t, "GET", "/admin/", nil, signIn(t, e, "root")).Body.String()
	newer, older := strings.Index(page, "Newer Author"), strings.Index(page, "Older Author")
	if newer < 0 || older < newer || !strings.Contains(page, "mara") || strings.Contains(page, "Trashed Author") {
		t.Errorf("recent changes are wrong: newer at %d, older at %d", newer, older)
	}
}
