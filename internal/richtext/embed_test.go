package richtext

import (
	"strings"
	"testing"
)

func video(attrs map[string]any) map[string]any {
	return map[string]any{"type": "doc", "content": []any{map[string]any{"type": "embed", "attrs": attrs}}}
}

func TestEmbed_RendersALinkWithItsPicture(t *testing.T) {
	got, err := RenderHTML(video(map[string]any{"provider": "youtube", "id": "dQw4w9WgXcQ", "title": `A "film"`, "thumbnail": "https://i.ytimg.com/vi/x/hq.jpg"}))
	if err != nil {
		t.Fatal(err)
	}
	want := `<figure class="rich-embed" data-embed="youtube" data-id="dQw4w9WgXcQ">` +
		`<a href="https://www.youtube.com/watch?v=dQw4w9WgXcQ"><img src="https://i.ytimg.com/vi/x/hq.jpg" alt="">A &#34;film&#34;</a></figure>`
	if got != want {
		t.Errorf("html =\n%s\nwant\n%s", got, want)
	}
	if got, _ = RenderHTML(video(map[string]any{"provider": "vimeo", "id": "1"})); !strings.Contains(got, ">https://vimeo.com/1</a>") {
		t.Errorf("an untitled video = %s, want its address as the text", got)
	}
}

func TestEmbed_RefusesWhatIsNotAnAllowedVideo(t *testing.T) {
	ok := map[string]any{"provider": "youtube", "id": "dQw4w9WgXcQ"}
	for name, change := range map[string][2]any{
		"provider":        {"provider", "example"},
		"id":              {"id", "../../x"},
		"thumbnail":       {"thumbnail", "https://tracker.example/p.gif"},
		"title":           {"title", strings.Repeat("x", 301)},
		"html":            {"html", "<iframe>"},
		"url":             {"url", "https://youtu.be/dQw4w9WgXcQ"},
		"hash on youtube": {"hash", "abc"},
	} {
		attrs := map[string]any{change[0].(string): change[1]}
		for k, v := range ok {
			if k != change[0] {
				attrs[k] = v
			}
		}
		if err := Validate(video(attrs)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The words of a map search are typed by a person, so they are escaped wherever they are written.
func TestEmbed_EscapesMapSearchWords(t *testing.T) {
	got, err := RenderHTML(video(map[string]any{"provider": "googlemaps", "id": `"><script>`}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "<script") || !strings.Contains(got, `data-id="&#34;&gt;&lt;script&gt;"`) {
		t.Errorf("html = %s", got)
	}
}
