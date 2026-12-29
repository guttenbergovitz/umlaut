package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSchedulePanel_SetViewAndCancelScheduleWithCSRF(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	ctx := context.Background()

	recPage := e.do(t, "GET", "/admin/articles/"+id, nil, cookie)
	if recPage.Code != http.StatusOK || !strings.Contains(recPage.Body.String(), "/admin/records/"+id+"/schedule") {
		t.Fatalf("editor page lacks schedule link: status %d", recPage.Code)
	}
	csrf := csrfFrom(t, recPage.Body.String())

	getSched := e.do(t, "GET", "/admin/records/"+id+"/schedule", nil, cookie)
	if getSched.Code != http.StatusOK || !strings.Contains(getSched.Body.String(), `name="publish_at"`) {
		t.Fatalf("GET schedule page = %d body=%s", getSched.Code, getSched.Body.String())
	}

	when := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	post := e.do(t, "POST", "/admin/records/"+id+"/schedule", url.Values{
		"csrf_token": {csrf}, "publish_at": {when}, "expire_at": {""}, "schedule_version": {"0"},
	}, cookie)
	if post.Code != http.StatusSeeOther {
		t.Fatalf("POST schedule = %d body=%s, want 303", post.Code, post.Body.String())
	}
	stored, err := e.svc.Get(ctx, "articles", id, false)
	if err != nil || stored.Schedule == nil || stored.Schedule.PublishAt == nil || !stored.Schedule.PublishAt.Equal(mustParse(t, when)) {
		t.Fatalf("stored schedule = %+v err=%v", stored.Schedule, err)
	}
	viewAfter := e.do(t, "GET", "/admin/records/"+id+"/schedule", nil, cookie).Body.String()
	if !strings.Contains(viewAfter, when) || !strings.Contains(viewAfter, "UTC") {
		t.Fatalf("schedule page does not show UTC deadline: %s", viewAfter)
	}

	// Invalid timestamp renders a 400 with field message, keeping CSRF clean.
	bad := e.do(t, "POST", "/admin/records/"+id+"/schedule", url.Values{
		"csrf_token": {csrf}, "publish_at": {"not-a-date"}, "schedule_version": {strconv.FormatInt(stored.Schedule.Version, 10)},
	}, cookie)
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "publish_at") {
		t.Fatalf("invalid schedule post = %d, want 400 with publish_at error", bad.Code)
	}

	// Cancel without CSRF is refused 403.
	noCsrf := e.do(t, "POST", "/admin/records/"+id+"/schedule/cancel", url.Values{}, cookie)
	if noCsrf.Code != http.StatusForbidden {
		t.Fatalf("cancel without CSRF = %d, want 403", noCsrf.Code)
	}

	cancel := e.do(t, "POST", "/admin/records/"+id+"/schedule/cancel", url.Values{
		"csrf_token": {csrf}, "schedule_version": {strconv.FormatInt(stored.Schedule.Version, 10)},
	}, cookie)
	if cancel.Code != http.StatusSeeOther {
		t.Fatalf("cancel POST = %d, want 303", cancel.Code)
	}
	finalRec, err := e.svc.Get(ctx, "articles", id, false)
	if err != nil {
		t.Fatal(err)
	}
	if finalRec.Schedule != nil && (finalRec.Schedule.PublishAt != nil || finalRec.Schedule.ExpireAt != nil) {
		t.Fatalf("cancel left deadlines: %+v", finalRec.Schedule)
	}
}

func mustParse(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
