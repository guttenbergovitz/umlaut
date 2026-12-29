package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSingleton_WithoutATitleIsNamedAfterItsType(t *testing.T) {
	e := newEnvModel(t, `
collections:
  main_menu:
    name: Main menu
    singleton: true
    fields:
      note: {type: text}
`)
	rec, err := e.svc.Create(context.Background(), "main_menu", map[string]any{"note": "x"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	for _, path := range []string{"/admin/main_menu/" + rec.ID, "/admin/main_menu/" + rec.ID + "/revisions", "/admin/records/" + rec.ID + "/usage"} {
		page := e.do(t, "GET", path, nil, cookie).Body.String()
		h1 := regexp.MustCompile(`(?s)<h1[^>]*>(.*?)</h1>`).FindString(page)
		if !strings.Contains(h1, "Main menu") || strings.Contains(h1, rec.ID) {
			t.Errorf("%s: heading = %q, want the type's name", path, h1)
		}
	}
}

func TestDiscard_IsOfferedOnlyWhenThereIsSomethingToDiscard(t *testing.T) {
	e := newEnvModel(t, "collections:\n  notes:\n    fields:\n      title: {type: text}\n")
	ctx := context.Background()
	rec, err := e.svc.Create(ctx, "notes", map[string]any{"title": "One"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	offered := func() bool {
		return strings.Contains(e.do(t, "GET", "/admin/notes/"+rec.ID, nil, cookie).Body.String(), "Discard changes")
	}
	if offered() {
		t.Error("a draft that was never published has nothing to go back to")
	}
	if _, err = e.svc.Publish(ctx, "notes", rec.ID); err != nil {
		t.Fatal(err)
	}
	if offered() {
		t.Error("a published record without changes has nothing to discard")
	}
	if _, err = e.svc.Update(ctx, "notes", rec.ID, map[string]any{"title": "Two"}); err != nil {
		t.Fatal(err)
	}
	if !offered() {
		t.Error("a changed record should offer to discard the changes")
	}
}

func TestTrash_MarksItsTypeInTheMenu(t *testing.T) {
	e := newEnvModel(t, "collections:\n  notes:\n    fields:\n      title: {type: text}\n")
	page := e.do(t, "GET", "/admin/notes/trash", nil, signIn(t, e, "root")).Body.String()
	if !regexp.MustCompile(`href="/admin/notes"[^>]*aria-current="page"`).MatchString(page) {
		t.Error("the type is not marked in the menu")
	}
}

// The browser's date and time input sends no zone; the form says UTC.
func TestSchedule_TakesTheBrowsersDateAndTimeAsUTC(t *testing.T) {
	e := newEnvModel(t, "collections:\n  notes:\n    fields:\n      title: {type: text}\n")
	ctx := context.Background()
	rec, err := e.svc.Create(ctx, "notes", map[string]any{"title": "One"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	path := "/admin/records/" + rec.ID + "/schedule"
	csrf := csrfFrom(t, e.do(t, "GET", path, nil, cookie).Body.String())
	for i, at := range []time.Time{
		time.Now().UTC().Add(3 * time.Hour).Truncate(time.Minute),
		time.Now().UTC().Add(4 * time.Hour).Truncate(time.Minute).Add(7 * time.Second),
	} {
		sent := at.Format([]string{"2006-01-02T15:04", "2006-01-02T15:04:05"}[i])
		got := e.do(t, "POST", path, url.Values{"csrf_token": {csrf}, "publish_at": {sent}}, cookie)
		if got.Code != http.StatusSeeOther {
			t.Fatalf("schedule at %s = %d", sent, got.Code)
		}
		stored, err := e.svc.Get(ctx, "notes", rec.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		if !stored.Schedule.PublishAt.Equal(at) {
			t.Errorf("stored %v, want %v", stored.Schedule.PublishAt, at)
		}
		if page := e.do(t, "GET", path, nil, cookie).Body.String(); !strings.Contains(page, `value="`+sent+`"`) {
			t.Errorf("the form does not show %s", sent)
		}
	}
}
