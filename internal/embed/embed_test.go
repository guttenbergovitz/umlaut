package embed

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type answer func(*http.Request) (*http.Response, error)

func (a answer) RoundTrip(r *http.Request) (*http.Response, error) { return a(r) }

func reply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestParse_ReadsTheSharingLinksOfBothProviders(t *testing.T) {
	const id = "dQw4w9WgXcQ"
	for link, want := range map[string]Video{
		"https://www.youtube.com/watch?v=" + id + "&t=42": {Provider: YouTube, ID: id},
		" https://youtu.be/" + id + "?si=x ":              {Provider: YouTube, ID: id},
		"https://m.youtube.com/shorts/" + id:              {Provider: YouTube, ID: id},
		"https://www.youtube-nocookie.com/embed/" + id:    {Provider: YouTube, ID: id},
		"https://vimeo.com/76979871":                      {Provider: Vimeo, ID: "76979871"},
		"https://vimeo.com/76979871/abc123def0":           {Provider: Vimeo, ID: "76979871", Hash: "abc123def0"},
		"https://player.vimeo.com/video/76979871?h=abc1":  {Provider: Vimeo, ID: "76979871", Hash: "abc1"},
	} {
		if got, ok := Parse(link); !ok || got != want {
			t.Errorf("%q = %+v, %v; want %+v", link, got, ok, want)
		}
	}
	for _, link := range []string{
		"", "youtube.com/watch?v=" + id, "ftp://youtu.be/" + id, "https://youtube.com.evil.example/watch?v=" + id,
		"https://evil.example/?u=https://youtu.be/" + id, "https://www.youtube.com/watch?v=short", "https://vimeo.com/channels",
		"https://www.youtube.com/playlist?list=x", "https://user@youtu.be/" + id,
	} {
		if got, ok := Parse(link); ok {
			t.Errorf("%q = %+v, want refused", link, got)
		}
	}
}

func TestLookup_AsksOnlyTheProvidersFixedAddress(t *testing.T) {
	var asked []string
	client := &http.Client{Transport: answer(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.String())
		return reply(200, `{"title":"A film","thumbnail_url":"https://i.ytimg.com/vi/x/hq.jpg","html":"<script>"}`), nil
	})}
	got, err := Lookup(context.Background(), client, Video{Provider: YouTube, ID: "dQw4w9WgXcQ"})
	if err != nil || got != (Info{Title: "A film", Thumbnail: "https://i.ytimg.com/vi/x/hq.jpg"}) {
		t.Fatalf("info = %+v, %v", got, err)
	}
	want := "https://www.youtube.com/oembed?format=json&url=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3DdQw4w9WgXcQ"
	if len(asked) != 1 || asked[0] != want {
		t.Errorf("asked %v", asked)
	}
}

func TestLookup_RefusesRedirectsLargeRepliesAndForeignThumbnails(t *testing.T) {
	v := Video{Provider: Vimeo, ID: "1"}
	for name, response := range map[string]func() *http.Response{
		"redirect": func() *http.Response {
			r := reply(302, "")
			r.Header.Set("Location", "http://127.0.0.1/")
			return r
		},
		"too large": func() *http.Response { return reply(200, `{"title":"`+strings.Repeat("a", maxReply)+`"}`) },
		"not found": func() *http.Response { return reply(404, "no") },
	} {
		calls := 0
		client := &http.Client{Transport: answer(func(*http.Request) (*http.Response, error) { calls++; return response(), nil })}
		if _, err := Lookup(context.Background(), client, v); err == nil || calls != 1 {
			t.Errorf("%s: err = %v after %d requests", name, err, calls)
		}
	}
	client := &http.Client{Transport: answer(func(*http.Request) (*http.Response, error) {
		return reply(200, `{"title":"t","thumbnail_url":"https://tracker.example/p.gif"}`), nil
	})}
	if got, err := Lookup(context.Background(), client, v); err != nil || got.Thumbnail != "" {
		t.Errorf("thumbnail = %q, %v; want it dropped", got.Thumbnail, err)
	}
}
