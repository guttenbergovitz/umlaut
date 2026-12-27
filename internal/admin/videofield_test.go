package admin

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

type videoTransport func(*http.Request) (*http.Response, error)

func (f videoTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A pasted link becomes a video value, and its provider is asked only when the video is new to the
// record.
func TestVideoField_AsksOnlyAboutANewVideo(t *testing.T) {
	calls := 0
	h := &handler{videos: &http.Client{Transport: videoTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"title":"A film"}`))}, nil
	})}}
	film := schema.Field{Type: schema.Video}
	fields := map[string]schema.Field{
		"trailer": film,
		"page": {Type: schema.Blocks, Repeatable: true, Blocks: map[string]schema.Field{
			"film": {Fields: map[string]schema.Field{"clip": film}},
		}},
	}
	coll := schema.Collection{Fields: fields}
	form := url.Values{"trailer": {"https://youtu.be/dQw4w9WgXcQ"}}
	data, raw := formValues(form, coll, nil)
	h.describeVideos(context.Background(), fields, data, nil)
	saved, _ := data["trailer"].(map[string]any)
	if calls != 1 || saved["title"] != "A film" || saved["provider"] != "youtube" {
		t.Fatalf("new video = %v after %d requests", saved, calls)
	}
	if rawValue(schema.Video, saved) != "https://www.youtube.com/watch?v=dQw4w9WgXcQ" || raw["trailer"] != "https://youtu.be/dQw4w9WgXcQ" {
		t.Errorf("form text = %q, typed %q", rawValue(schema.Video, saved), raw["trailer"])
	}
	// The same film again, this time inside a section too.
	again, _ := formValues(url.Values{"trailer": {rawValue(schema.Video, saved)}}, coll, nil)
	again["page"] = []any{map[string]any{"type": "film", "clip": typedValue(schema.Video, "https://youtu.be/dQw4w9WgXcQ")}}
	h.describeVideos(context.Background(), fields, again, data)
	clip := again["page"].([]any)[0].(map[string]any)["clip"].(map[string]any)
	if calls != 1 || clip["title"] != "A film" || again["trailer"].(map[string]any)["title"] != "A film" {
		t.Errorf("known video = %v after %d requests", clip, calls)
	}
	// What is not a video stays text, for the schema to refuse on the field.
	if got := typedValue(schema.Video, "https://example.org/x"); got != "https://example.org/x" {
		t.Errorf("other link = %v", got)
	}
}
