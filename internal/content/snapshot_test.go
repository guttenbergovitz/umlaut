package content

import (
	"errors"
	"testing"
)

// publishedTitle is the title a public reader sees of a record, or "" when it is not public.
func publishedTitle(t *testing.T, s *Service, id string) string {
	t.Helper()
	rec, err := s.Get(t.Context(), "articles", id, true)
	if errors.Is(err, ErrNotFound) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	title, _ := rec.Data["title"].(string)
	return title
}

func TestPublish_PublicReadsKeepTheSnapshotNotLaterDraftEdits(t *testing.T) {
	s := newService(t)
	rec, err := s.Create(t.Context(), "articles", map[string]any{"title": "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(t.Context(), "articles", rec.ID, map[string]any{"title": "Second"}); err != nil {
		t.Fatal(err)
	}

	if got := publishedTitle(t, s, rec.ID); got != "First" {
		t.Errorf("public title after a draft edit = %q, want the published First", got)
	}
	draft, err := s.Get(t.Context(), "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Data["title"] != "Second" {
		t.Errorf("draft title = %v, want Second", draft.Data["title"])
	}
}

func TestPublish_RepublishReplacesTheSnapshot(t *testing.T) {
	s := newService(t)
	rec, err := s.Create(t.Context(), "articles", map[string]any{"title": "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(t.Context(), "articles", rec.ID, map[string]any{"title": "Second"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if got := publishedTitle(t, s, rec.ID); got != "Second" {
		t.Errorf("public title after republish = %q, want Second", got)
	}
}

func TestUnpublish_RemovesThePublicVersion(t *testing.T) {
	s := newService(t)
	rec, err := s.Create(t.Context(), "articles", map[string]any{"title": "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Unpublish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if got := publishedTitle(t, s, rec.ID); got != "" {
		t.Errorf("public title after unpublish = %q, want no public record", got)
	}
}

func TestPublicList_ShowsTheSnapshot(t *testing.T) {
	s := newService(t)
	rec, err := s.Create(t.Context(), "articles", map[string]any{"title": "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(t.Context(), "articles", rec.ID, map[string]any{"title": "Second"}); err != nil {
		t.Fatal(err)
	}
	page, err := s.ListPage(t.Context(), "articles", true, ListQuery{Pattern: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Data["title"] != "First" {
		t.Errorf("public list = %v, want the published First", page.Items)
	}
}
