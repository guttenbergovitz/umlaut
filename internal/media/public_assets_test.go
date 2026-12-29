package media_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

func TestPublicAssetProvider_PublishedOnlyPresetsAndOriginalAndBaseURL(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  pages:
    fields:
      title: {type: text, required: true}
      cover: {type: image}
      body: {type: richtext}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	origDir := t.TempDir()
	disk := media.DiskStore{Dir: origDir}
	d, err := derive.New(derive.Config{
		CacheDir: t.TempDir(), MaxConcurrent: 2,
		Presets: []derive.Preset{
			{Name: "large", Width: 100, Height: 0, Fit: "scale-down"},
			{Name: "thumb", Width: 20, Height: 20, Fit: "cover"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ms := media.New(svc, disk, 10<<20, media.WithDeriver(d))

	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	if err = png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	up, err := ms.Upload(ctx, "", "Nasz zespół", "team.png", buf.Bytes())
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if _, err = ms.Publish(ctx, up.ID); err != nil {
		t.Fatal(err)
	}

	provider := media.NewPublicAssetProvider(ms, "https://cdn.example.test/")
	res, err := provider.ResolvePublicMedia(ctx, up.ID)
	if err != nil || res == nil {
		t.Fatalf("ResolvePublicMedia = (%v, %v)", res, err)
	}
	asset := res.Asset
	if !strings.HasPrefix(asset.URL, "https://cdn.example.test/media/") || !strings.HasSuffix(asset.URL, "/large.webp") {
		t.Fatalf("default URL = %s, want large preset on cdn base", asset.URL)
	}
	if asset.Width != 100 || asset.Height != 50 {
		t.Fatalf("large scale-down dims = %dx%d, want 100x50", asset.Width, asset.Height)
	}
	if asset.Alt != "Nasz zespół" || asset.MIME != "image/png" {
		t.Fatalf("asset alt/mime = %q / %q", asset.Alt, asset.MIME)
	}
	if len(asset.Variants) != 3 {
		t.Fatalf("variants = %+v, want original, large, thumb", asset.Variants)
	}
	// Verify variant files exist in Files and decode with expected dimensions.
	for name, v := range asset.Variants {
		var key string
		if strings.HasPrefix(v.URL, "https://cdn.example.test/") {
			key = strings.TrimPrefix(v.URL, "https://cdn.example.test/")
		}
		b, ok := res.Files[key]
		if !ok {
			t.Fatalf("variant %s URL key %s not in Files (%v)", name, key, mapKeys(res.Files))
		}
		cfg, _, decErr := image.DecodeConfig(bytes.NewReader(b))
		if decErr != nil {
			t.Fatalf("variant %s bytes not decodable as image: %v", name, decErr)
		}
		if v.Width != cfg.Width || v.Height != cfg.Height {
			t.Fatalf("variant %s recorded dims %dx%d != decoded %dx%d", name, v.Width, v.Height, cfg.Width, cfg.Height)
		}
	}

	// Unpublished media never resolve to public assets.
	up2, err := ms.Upload(ctx, "", "Draft file", "draft.png", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	// Force unpublished state even if Upload created it published.
	if _, err = svc.Unpublish(ctx, schema.MediaType, up2.ID); err != nil {
		t.Fatal(err)
	}
	if got, rerr := provider.ResolvePublicMedia(ctx, up2.ID); rerr != nil || got != nil {
		t.Fatalf("unpublished media resolved to %+v (%v), want nil", got, rerr)
	}

	// Integration with snapshot.Publisher writing to DirSink.
	sinkDir := t.TempDir()
	pub := snapshot.New(snapshot.DirSink{Dir: sinkDir}, snapshot.WithModel(model), snapshot.WithMediaProvider(provider))
	rec := content.Record{
		ID: "p1", Type: "pages", Published: true,
		Data: map[string]any{
			"title": "Landing",
			"cover": up.ID,
			"body": map[string]any{
				"type": "doc",
				"content": []any{
					map[string]any{"type": "image", "attrs": map[string]any{"media": up.ID, "alt": "Alt"}},
				},
			},
		},
	}
	if err = pub.Sync(ctx, "pages", []content.Record{rec}); err != nil {
		t.Fatalf("Sync with media: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(sinkDir, "pages", "p1.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, `"/media/`) {
		t.Fatalf("snapshot JSON contains editor /media/ URLs: %s", text)
	}
	if !strings.Contains(text, `"assets"`) || !strings.Contains(text, "https://cdn.example.test/media/") {
		t.Fatalf("snapshot JSON missing assets or public URLs: %s", text)
	}
	// All files listed in resolved media were written to the public sink directory.
	for key := range res.Files {
		if _, statErr := os.Stat(filepath.Join(sinkDir, filepath.FromSlash(key))); statErr != nil {
			t.Fatalf("media object %s not written to snapshot sink: %v", key, statErr)
		}
	}

	// Without base URL, URLs are root-relative /media/... paths.
	rootProv := media.NewPublicAssetProvider(ms, "")
	rres, rerr := rootProv.ResolvePublicMedia(ctx, up.ID)
	if rerr != nil || rres == nil || !strings.HasPrefix(rres.Asset.URL, "/media/") {
		t.Fatalf("root-relative asset URL = %+v err=%v", rres, rerr)
	}
}

func mapKeys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
