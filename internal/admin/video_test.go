package admin_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVideoLookup_AsksTheProviderForAKnownLinkOnly(t *testing.T) {
	calls, status := 0, http.StatusOK
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"title":"A film"}`))}, nil
	})}
	base := newRelationsEnv(t)
	e := env{h: admin.New(base.ids, base.svc, nil, admin.WithVideoClient(client)), ids: base.ids, svc: base.svc}
	look := func(link string, cookie *http.Cookie) (int, string) {
		got := e.do(t, "GET", "/admin/video-lookup?url="+link, nil, cookie)
		return got.Code, got.Body.String()
	}
	if code, _ := look("https://youtu.be/dQw4w9WgXcQ", nil); code == http.StatusOK || calls != 0 {
		t.Fatalf("without a session = %d after %d requests", code, calls)
	}
	cookie := signIn(t, e, "root")
	if code, _ := look("https://evil.example/x", cookie); code != http.StatusUnprocessableEntity || calls != 0 {
		t.Fatalf("unknown link = %d after %d requests", code, calls)
	}
	if code, body := look("https://youtu.be/dQw4w9WgXcQ", cookie); code != http.StatusOK || !strings.Contains(body, `"title":"A film"`) || !strings.Contains(body, `"id":"dQw4w9WgXcQ"`) {
		t.Fatalf("lookup = %d %s", code, body)
	}
	// A provider that fails still leaves the video usable by its link.
	status = http.StatusNotFound
	if code, body := look("https://youtu.be/dQw4w9WgXcQ", cookie); code != http.StatusBadGateway || !strings.Contains(body, `"value":{`) || !strings.Contains(body, `"error":`) {
		t.Fatalf("failed lookup = %d %s", code, body)
	}
}
