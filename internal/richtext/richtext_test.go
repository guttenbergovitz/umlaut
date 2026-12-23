package richtext

import (
	"strings"
	"testing"
)

func TestRenderHTML_RendersAllowedSubsetAndEscapesText(t *testing.T) {
	doc := map[string]any{
		"type": "doc",
		"content": []any{
			map[string]any{
				"type":    "heading",
				"attrs":   map[string]any{"level": float64(2)},
				"content": []any{map[string]any{"type": "text", "text": "Zażółć & <script>"}},
			},
			map[string]any{
				"type": "paragraph",
				"content": []any{
					map[string]any{
						"type": "text",
						"text": "Hello",
						"marks": []any{
							map[string]any{"type": "bold"},
							map[string]any{"type": "italic"},
						},
					},
					map[string]any{"type": "hardBreak"},
					map[string]any{
						"type": "text",
						"text": "docs",
						"marks": []any{
							map[string]any{"type": "link", "attrs": map[string]any{"href": "https://example.com/a?x=1&y=2"}},
						},
					},
				},
			},
			map[string]any{
				"type":  "orderedList",
				"attrs": map[string]any{"start": float64(3)},
				"content": []any{
					map[string]any{
						"type": "listItem",
						"content": []any{
							map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "item"}}},
						},
					},
				},
			},
			map[string]any{
				"type": "bulletList",
				"content": []any{
					map[string]any{
						"type": "listItem",
						"content": []any{
							map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "dot"}}},
						},
					},
				},
			},
			map[string]any{
				"type": "blockquote",
				"content": []any{
					map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "quote"}}},
				},
			},
		},
	}

	got, err := RenderHTML(doc)
	if err != nil {
		t.Fatalf("RenderHTML error = %v", err)
	}
	want := `<h2>Zażółć &amp; &lt;script&gt;</h2>` +
		`<p><em><strong>Hello</strong></em><br><a href="https://example.com/a?x=1&amp;y=2">docs</a></p>` +
		`<ol start="3"><li><p>item</p></li></ol>` +
		`<ul><li><p>dot</p></li></ul>` +
		`<blockquote><p>quote</p></blockquote>`
	if got != want {
		t.Fatalf("RenderHTML =\n%s\nwant\n%s", got, want)
	}
}

func TestValidate_RejectsUnsupportedNodesMarksAndAttributes(t *testing.T) {
	cases := []struct {
		name     string
		doc      any
		wantPath string
	}{
		{"not an object", "hello", "expected a document object"},
		{"wrong root type", map[string]any{"type": "paragraph"}, "type:"},
		{"extra root attr", map[string]any{"type": "doc", "foo": 1}, "foo:"},
		{
			"heading level 1",
			map[string]any{"type": "doc", "content": []any{
				map[string]any{"type": "heading", "attrs": map[string]any{"level": float64(1)}},
			}},
			"content[0].attrs.level",
		},
		{
			"unsupported block",
			map[string]any{"type": "doc", "content": []any{
				map[string]any{"type": "codeBlock"},
			}},
			"content[0].type",
		},
		{
			"unsupported mark",
			map[string]any{"type": "doc", "content": []any{
				map[string]any{"type": "paragraph", "content": []any{
					map[string]any{"type": "text", "text": "x", "marks": []any{map[string]any{"type": "underline"}}},
				}},
			}},
			"content[0].content[0].marks[0].type",
		},
		{
			"javascript href",
			map[string]any{"type": "doc", "content": []any{
				map[string]any{"type": "paragraph", "content": []any{
					map[string]any{"type": "text", "text": "x", "marks": []any{
						map[string]any{"type": "link", "attrs": map[string]any{"href": "javascript:alert(1)"}},
					}},
				}},
			}},
			"content[0].content[0].marks[0].attrs.href",
		},
		{
			"extra link attr",
			map[string]any{"type": "doc", "content": []any{
				map[string]any{"type": "paragraph", "content": []any{
					map[string]any{"type": "text", "text": "x", "marks": []any{
						map[string]any{"type": "link", "attrs": map[string]any{"href": "/ok", "target": "_blank"}},
					}},
				}},
			}},
			"target",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.doc)
			if err == nil {
				t.Fatalf("Validate succeeded, want error containing %q", tc.wantPath)
			}
			if !strings.Contains(err.Error(), tc.wantPath) {
				t.Fatalf("Validate error = %q, want substring %q", err.Error(), tc.wantPath)
			}
		})
	}
}

func TestValidHref(t *testing.T) {
	cases := []struct {
		href string
		want bool
	}{
		{"https://example.com/path", true},
		{"http://example.com", true},
		{"/about", true},
		{"#section-1", true},
		{"//evil.com", false},
		{"javascript:alert(1)", false},
		{"mailto:a@b.com", false},
		{"https://example.com/a b", false},
		{"https://example.com/%ZZ", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := ValidHref(tc.href); got != tc.want {
			t.Errorf("ValidHref(%q) = %v, want %v", tc.href, got, tc.want)
		}
	}
}

func TestImageBlock_ValidateRenderAndMediaIDs(t *testing.T) {
	doc := map[string]any{
		"type": "doc",
		"content": []any{
			map[string]any{
				"type":  "image",
				"attrs": map[string]any{"media": "00000042", "alt": `Hero "image" & <alt>`, "caption": "Caption"},
			},
			map[string]any{
				"type": "blockquote",
				"content": []any{
					map[string]any{
						"type":  "image",
						"attrs": map[string]any{"media": "00000007"},
					},
					map[string]any{
						"type":  "image",
						"attrs": map[string]any{"media": "00000042"},
					},
				},
			},
		},
	}

	got, err := RenderHTML(doc)
	if err != nil {
		t.Fatalf("RenderHTML error = %v", err)
	}
	want := `<figure><img src="/media/00000042/large.webp" alt="Hero &#34;image&#34; &amp; &lt;alt&gt;"><figcaption>Caption</figcaption></figure>` +
		`<blockquote><figure><img src="/media/00000007/large.webp" alt=""></figure><figure><img src="/media/00000042/large.webp" alt=""></figure></blockquote>`
	if got != want {
		t.Fatalf("RenderHTML =\n%s\nwant\n%s", got, want)
	}

	ids := MediaIDs(doc)
	if len(ids) != 2 || ids[0] != "00000007" || ids[1] != "00000042" {
		t.Fatalf("MediaIDs = %v, want [00000007 00000042]", ids)
	}

	bad := []struct {
		name     string
		node     map[string]any
		wantPath string
	}{
		{"url instead of id", map[string]any{"type": "image", "attrs": map[string]any{"media": "https://evil.test/x.png"}}, "content[0].attrs.media"},
		{"path slash", map[string]any{"type": "image", "attrs": map[string]any{"media": "../x"}}, "content[0].attrs.media"},
		{"alt too long", map[string]any{"type": "image", "attrs": map[string]any{"media": "m1", "alt": strings.Repeat("ą", 1001)}}, "content[0].attrs.alt"},
		{"caption too long", map[string]any{"type": "image", "attrs": map[string]any{"media": "m1", "caption": strings.Repeat("ż", 501)}}, "content[0].attrs.caption"},
		{"content disallowed", map[string]any{"type": "image", "attrs": map[string]any{"media": "m1"}, "content": []any{}}, "content[0].content"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(map[string]any{"type": "doc", "content": []any{tc.node}})
			if err == nil || !strings.Contains(err.Error(), tc.wantPath) {
				t.Fatalf("Validate error = %v, want substring %q", err, tc.wantPath)
			}
		})
	}
}
