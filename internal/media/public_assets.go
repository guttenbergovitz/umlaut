package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

// PublicAssetProvider materialises public media variants into the public snapshot bucket and builds
// public URLs for snapshot records (ADR 0069). It resolves only published media-library records from
// their published live copy, never unpublished drafts or form-private uploads.
type PublicAssetProvider struct {
	svc     *content.Service
	store   Store
	deriver *derive.Deriver
	baseURL string
}

var _ snapshot.MediaProvider = (*PublicAssetProvider)(nil)

// NewPublicAssetProvider builds a provider over the media service's original store and deriver. baseURL
// is the public snapshot distribution base URL (for example https://d123.cloudfront.net); when empty,
// returned URLs are root-relative (/media/...).
func NewPublicAssetProvider(s *Service, baseURL string) *PublicAssetProvider {
	return &PublicAssetProvider{
		svc: s.content, store: s.store, deriver: s.deriver,
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
	}
}

// ResolvePublicMedia implements snapshot.MediaProvider. It returns (nil, nil) when mediaID does not name
// a currently published media-library record with a supported MIME type.
func (p *PublicAssetProvider) ResolvePublicMedia(ctx context.Context, mediaID string) (*snapshot.ResolvedMedia, error) {
	if mediaID == "" {
		return nil, nil
	}
	rec, err := p.svc.Get(ctx, schema.MediaType, mediaID, true)
	if errors.Is(err, content.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get published media %s: %w", mediaID, err)
	}
	mime, _ := rec.Data["mime"].(string)
	ext, ok := storedExt[mime]
	if !ok {
		return nil, nil
	}
	origName := rec.ID + "." + ext
	origBytes, err := p.store.Get(origName)
	if err != nil {
		return nil, fmt.Errorf("read original of public media %s: %w", mediaID, err)
	}

	version := versionSegment(rec, origBytes)
	keyPrefix := "media/" + rec.ID + "/" + version + "/"
	files := make(map[string][]byte)
	variants := make(map[string]snapshot.AssetVariant)

	origW, _ := numberOf(rec.Data["width"])
	origH, _ := numberOf(rec.Data["height"])
	origKey := keyPrefix + "original." + ext
	files[origKey] = origBytes
	variants["original"] = snapshot.AssetVariant{
		URL: p.publicURL(origKey), Width: int(origW), Height: int(origH),
	}

	presetNames := []string{}
	if _, raster := originalExt[mime]; raster && p.deriver != nil {
		for _, name := range p.deriver.PresetNames() {
			variantBytes, verr := p.deriver.Variant(ctx, derive.Request{
				MediaID: rec.ID, Version: origName, Source: origBytes,
				Preset: name, Format: "webp", Focal: focalOf(rec), Crop: cropOf(rec),
			})
			if verr != nil {
				return nil, fmt.Errorf("render public preset %s of %s: %w", name, mediaID, verr)
			}
			dims, _, derr := image.DecodeConfig(bytes.NewReader(variantBytes))
			if derr != nil {
				return nil, fmt.Errorf("measure public preset %s of %s: %w", name, mediaID, derr)
			}
			vKey := keyPrefix + name + ".webp"
			files[vKey] = variantBytes
			variants[name] = snapshot.AssetVariant{URL: p.publicURL(vKey), Width: dims.Width, Height: dims.Height}
			presetNames = append(presetNames, name)
		}
	}

	// Default display URL: large preset if present, else first preset alphabetically, else original.
	chosen := variants["original"]
	if large, ok := variants["large"]; ok {
		chosen = large
	} else if len(presetNames) > 0 {
		chosen = variants[presetNames[0]]
	}

	alt, _ := rec.Data["alt"].(string)
	if alt == "" {
		alt, _ = rec.Data["title"].(string)
	}
	asset := snapshot.MediaAsset{
		URL: chosen.URL, Width: chosen.Width, Height: chosen.Height,
		Alt: alt, MIME: mime, Variants: variants,
	}
	fx, okx := rec.Data["focal_x"].(float64)
	fy, oky := rec.Data["focal_y"].(float64)
	if okx && oky {
		asset.Focal = &snapshot.AssetPoint{X: fx, Y: fy}
	}
	return &snapshot.ResolvedMedia{Asset: asset, Files: files}, nil
}

func (p *PublicAssetProvider) publicURL(key string) string {
	if p.baseURL != "" {
		return p.baseURL + "/" + key
	}
	return "/" + key
}

func versionSegment(rec content.Record, origBytes []byte) string {
	if rec.LastPublishedAt != nil {
		return strconv.FormatInt(rec.LastPublishedAt.UnixNano(), 10)
	}
	sum := sha256.Sum256(origBytes)
	return hex.EncodeToString(sum[:])[:12]
}
