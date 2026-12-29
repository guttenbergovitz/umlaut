package snapshot_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

type stubMediaProvider struct {
	items map[string]*snapshot.ResolvedMedia
	err   error
}

func (s *stubMediaProvider) ResolvePublicMedia(_ context.Context, mediaID string) (*snapshot.ResolvedMedia, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.items[mediaID], nil
}

func TestSnapshot_AssetsCollectedFromFieldsGroupsBlocksAndRichText(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  pages:
    fields:
      title: {type: text}
      hero: {type: image}
      gallery: {type: image, multiple: true}
      attachments: {type: file}
      teaser:
        type: group
        fields:
          icon: {type: image}
      steps:
        type: group
        repeatable: true
        fields:
          pic: {type: image}
      sections:
        type: blocks
        repeatable: true
        blocks:
          banner:
            fields:
              bg: {type: image}
      body: {type: richtext}
`))
	if err != nil {
		t.Fatal(err)
	}

	mkAsset := func(id string) *snapshot.ResolvedMedia {
		return &snapshot.ResolvedMedia{
			Asset: snapshot.MediaAsset{
				URL: "https://assets.example.test/media/" + id + "/1/large.webp", Width: 100, Height: 50,
				Alt: "Alt " + id, MIME: "image/png",
				Variants: map[string]snapshot.AssetVariant{
					"original": {URL: "https://assets.example.test/media/" + id + "/1/original.png", Width: 200, Height: 100},
					"large":    {URL: "https://assets.example.test/media/" + id + "/1/large.webp", Width: 100, Height: 50},
				},
			},
			Files: map[string][]byte{"media/" + id + "/1/large.webp": []byte("webp-" + id)},
		}
	}
	provider := &stubMediaProvider{items: map[string]*snapshot.ResolvedMedia{
		"m-hero": mkAsset("m-hero"),
		"m-g1":   mkAsset("m-g1"),
		"m-g2":   mkAsset("m-g2"),
		"m-file": mkAsset("m-file"),
		"m-grp":  mkAsset("m-grp"),
		"m-step": mkAsset("m-step"),
		"m-blk":  mkAsset("m-blk"),
		"m-rt":   mkAsset("m-rt"),
		// m-unpub intentionally missing -> unpublished media
	}}

	dir := t.TempDir()
	pub := snapshot.New(snapshot.DirSink{Dir: dir}, snapshot.WithModel(model), snapshot.WithMediaProvider(provider))
	rec := content.Record{
		ID: "p1", Type: "pages", Published: true,
		Data: map[string]any{
			"title": "With media", "hero": "m-hero", "gallery": []any{"m-g1", "m-g2", "m-unpub"},
			"attachments": "m-file", "unreferenced": "m-not-referenced",
			"teaser": map[string]any{"icon": "m-grp"},
			"steps":  []any{map[string]any{"pic": "m-step"}},
			"sections": []any{
				map[string]any{"type": "banner", "bg": "m-blk"},
			},
			"body": map[string]any{
				"type": "doc",
				"content": []any{
					map[string]any{"type": "image", "attrs": map[string]any{"media": "m-rt", "alt": "Rich"}},
					map[string]any{"type": "image", "attrs": map[string]any{"media": "m-unpub", "alt": "Hidden"}},
				},
			},
		},
	}
	// "unreferenced" is not a model field; keep model fields only.
	delete(rec.Data, "unreferenced")

	if err = pub.Sync(t.Context(), "pages", []content.Record{rec}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pages", "p1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var obj struct {
		Assets map[string]snapshot.MediaAsset `json:"assets"`
		HTML   map[string]string              `json:"html"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	wantIDs := []string{"m-blk", "m-file", "m-g1", "m-g2", "m-hero", "m-rt", "m-step", "m-grp"}
	if len(obj.Assets) != len(wantIDs) {
		t.Fatalf("assets count = %d (%v), want %d", len(obj.Assets), keysOfAssets(obj.Assets), len(wantIDs))
	}
	for _, id := range wantIDs {
		if _, ok := obj.Assets[id]; !ok {
			t.Errorf("missing asset for %s", id)
		}
	}
	if _, exists := obj.Assets["m-unpub"]; exists {
		t.Error("unpublished media appeared in assets")
	}
	if strings.Contains(obj.HTML["body"], `src="/media/`) || !strings.Contains(obj.HTML["body"], "https://assets.example.test/media/m-rt/") {
		t.Errorf("rich-text html does not use public asset URL: %s", obj.HTML["body"])
	}
	// Unpublished image in html gets empty src, never an editor /media/ URL.
	if !strings.Contains(obj.HTML["body"], `src=""`) {
		t.Errorf("unresolved media in html should have empty src: %s", obj.HTML["body"])
	}
	// Unreferenced media file must NOT be written publicly.
	if _, statErr := os.Stat(filepath.Join(dir, "media", "m-unpub")); !os.IsNotExist(statErr) {
		t.Errorf("unpublished media file directory exists on public sink")
	}

	// ApplyDelta unpublishing the page removes page objects but keeps shared media files (referenced elsewhere).
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: rec.ID, Record: nil, Version: 10}}); err != nil {
		t.Fatalf("ApplyDelta remove page: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "media", "m-hero", "1", "large.webp")); statErr != nil {
		t.Fatalf("media variant file was deleted on page unpublish: %v", statErr)
	}
}

func TestSnapshot_MediaProviderErrorFailsDeltaSoMarkerCanRetry(t *testing.T) {
	model, _ := schema.Load([]byte(`collections:
  pages:
    fields:
      cover: {type: image}
`))
	provider := &stubMediaProvider{err: errors.New("originals bucket unavailable")}
	pub := snapshot.New(newMemVersionedSink(), snapshot.WithModel(model), snapshot.WithMediaProvider(provider))
	rec := content.Record{ID: "p1", Type: "pages", Published: true, Data: map[string]any{"cover": "m1"}}
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: rec.ID, Record: &rec, Version: 1}}); err == nil {
		t.Fatal("ApplyDelta succeeded despite media provider failure; must return error to retain dirty marker")
	}
}

func TestContract_MediaAssetGoldenMatchesPublisher(t *testing.T) {
	dir := t.TempDir()
	pub := snapshot.New(snapshot.DirSink{Dir: dir}, snapshot.WithModel(testMediaPagesModel(t)),
		snapshot.WithMediaProvider(&stubMediaProvider{items: map[string]*snapshot.ResolvedMedia{
			"media-1": {
				Asset: snapshot.MediaAsset{
					URL: "https://cdn.example.test/media/media-1/1798470000000000000/large.webp", Width: 1600, Height: 1067,
					Alt: "Zespół", MIME: "image/png",
					Variants: map[string]snapshot.AssetVariant{
						"original": {URL: "https://cdn.example.test/media/media-1/1798470000000000000/original.png", Width: 2400, Height: 1600},
						"large":    {URL: "https://cdn.example.test/media/media-1/1798470000000000000/large.webp", Width: 1600, Height: 1067},
					},
				},
				Files: map[string][]byte{
					"media/media-1/1798470000000000000/original.png": []byte("orig-bytes"),
					"media/media-1/1798470000000000000/large.webp":   []byte("large-bytes"),
				},
			},
		}}))
	rec := content.Record{
		ID: "01a1b2c3d4e5f60718293a4b5c6d7e8f", Type: "pages", Published: true,
		Data: map[string]any{
			"title": "Zespół i kontakt",
			"cover": "media-1",
			"body": map[string]any{
				"type": "doc",
				"content": []any{
					map[string]any{"type": "image", "attrs": map[string]any{"media": "media-1", "alt": "Zespół"}},
				},
			},
		},
	}
	if err := pub.Sync(t.Context(), "pages", []content.Record{rec}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	gotRaw, err := os.ReadFile(filepath.Join(dir, "pages", rec.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	wantRaw, err := os.ReadFile("../../contracts/snapshot/media-record.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(gotRaw, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(wantRaw, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("publisher media output != golden media-record.example.json:\ngot:  %s\nwant: %s", gotRaw, wantRaw)
	}
}

func testMediaPagesModel(t *testing.T) *schema.Model {
	t.Helper()
	m, err := schema.Load([]byte(`
collections:
  pages:
    fields:
      title: {type: text}
      cover: {type: image}
      body: {type: richtext}
`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func keysOfAssets(m map[string]snapshot.MediaAsset) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
