package admin_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type paletteResp struct {
	Groups []struct {
		Label string `json:"label"`
		Items []struct {
			Title string `json:"title"`
			Href  string `json:"href"`
			Meta  string `json:"meta"`
		} `json:"items"`
	} `json:"groups"`
}

func TestPalette_FindsRecordsTypesAndWorkspace(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	made, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Palette find"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	rec := e.do(t, "GET", "/admin/search?q="+made.ID, nil, cookie)
	if rec.Code != 200 {
		t.Fatalf("palette = %d, want 200", rec.Code)
	}
	var got paletteResp
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("palette body is not JSON: %v", err)
	}
	if len(got.Groups) != 3 || got.Groups[0].Label != "Records" || got.Groups[1].Label != "Content types" || got.Groups[2].Label != "Workspace" {
		t.Fatalf("groups = %+v, want Records, Content types, Workspace", got.Groups)
	}
	if len(got.Groups[0].Items) != 1 || got.Groups[0].Items[0].Title != "Palette find" {
		t.Errorf("records = %+v, want the article with that ID", got.Groups[0].Items)
	}
	if text := e.do(t, "GET", "/admin/search?q=palette", nil, cookie).Body.String(); strings.Contains(text, "Palette find") {
		t.Error("the palette searched record text; it finds records by ID only (ADR 0052)")
	}
	all := e.do(t, "GET", "/admin/search?q=", nil, cookie).Body.String()
	if !strings.Contains(all, `"title":"Users"`) {
		t.Error("a user manager should see the administration pages")
	}
}

func TestPalette_RequiresSignIn(t *testing.T) {
	e := newEntriesEnv(t)
	rec := e.do(t, "GET", "/admin/search?q=x", nil, nil)
	if strings.Contains(rec.Body.String(), `"groups"`) {
		t.Error("an anonymous request received palette results")
	}
}
