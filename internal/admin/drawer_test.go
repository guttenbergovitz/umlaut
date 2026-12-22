package admin_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The related-record drawer edits one record on its own (ADR 0025). Its form is a fragment without
// the page shell, and a save answers with the record's id, label and status, or with the form again
// and the field errors.

func TestDrawer_ShowsTheRecordAsAFragment(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	cookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/drawer/authors/"+ana, nil, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("drawer = %d, want 200: %s", got.Code, got.Body.String())
	}
	body := got.Body.String()
	if strings.Contains(body, "<html") {
		t.Error("drawer answered with the whole page; it must be a fragment")
	}
	if !strings.Contains(body, `action="/admin/drawer/authors/`+ana+`"`) {
		t.Errorf("drawer form does not post to its own route: %s", body)
	}
	if !strings.Contains(body, `value="Ana"`) {
		t.Error("drawer does not show the record's current name")
	}
}

func TestDrawer_SaveAnswersWithIDLabelAndStatus(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/drawer/authors/"+ana, nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/drawer/authors/"+ana, url.Values{"csrf_token": {csrf}, "name": {"Ana Lovelace"}}, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("save = %d, want 200: %s", got.Code, got.Body.String())
	}
	var summary struct {
		ID     string `json:"id"`
		Label  string `json:"label"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &summary); err != nil {
		t.Fatalf("save answer is not JSON: %v: %s", err, got.Body.String())
	}
	if summary.ID != ana || summary.Label != "Ana Lovelace" || summary.Status == "" {
		t.Errorf("summary = %+v, want id %s, label Ana Lovelace and a status", summary, ana)
	}
	rec, err := e.svc.Get(t.Context(), "authors", ana, false)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Data["name"] != "Ana Lovelace" {
		t.Errorf("stored name = %v, want Ana Lovelace", rec.Data["name"])
	}
}

func TestDrawer_InvalidSaveKeepsTheRecordAndShowsTheError(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/drawer/authors/"+ana, nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/drawer/authors/"+ana, url.Values{"csrf_token": {csrf}, "name": {""}}, cookie)
	if got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid save = %d, want 422: %s", got.Code, got.Body.String())
	}
	if strings.Contains(got.Body.String(), "<html") {
		t.Error("invalid save answered with the whole page; it must be the form fragment")
	}
	rec, err := e.svc.Get(t.Context(), "authors", ana, false)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Data["name"] != "Ana" {
		t.Errorf("stored name = %v after an invalid save, want Ana unchanged", rec.Data["name"])
	}
}

func TestDrawer_SaveWithoutCSRFIsForbidden(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	cookie := signIn(t, e, "root")
	got := e.do(t, "POST", "/admin/drawer/authors/"+ana, url.Values{"name": {"Hacked"}}, cookie)
	if got.Code != http.StatusForbidden {
		t.Fatalf("save without csrf = %d, want 403", got.Code)
	}
}

func TestDrawer_UnknownRecordIsNotFound(t *testing.T) {
	e := newRelationsEnv(t)
	cookie := signIn(t, e, "root")
	if got := e.do(t, "GET", "/admin/drawer/authors/missing", nil, cookie); got.Code != http.StatusNotFound {
		t.Fatalf("drawer of a missing record = %d, want 404", got.Code)
	}
}
