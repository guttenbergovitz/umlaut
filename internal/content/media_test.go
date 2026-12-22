package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func mediaService(t *testing.T) *content.Service {
	t.Helper()
	m, err := schema.Load([]byte(`collections:
  articles:
    fields:
      title: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(m, content.NewMemoryRepository())
}

// fileFields are what only an upload may set (ADR 0049).
var fileFields = map[string]any{"filename": "a.png", "mime": "image/png", "bytes": 10, "width": 2, "height": 3}

func TestMedia_GenericCreateIsRefused(t *testing.T) {
	svc := mediaService(t)
	_, err := svc.CreateOwned(context.Background(), "media", map[string]any{"title": "x"}, "u1")
	if !errors.Is(err, content.ErrUploadOnly) {
		t.Errorf("create media = %v, want ErrUploadOnly", err)
	}
}

func TestMedia_UploadCreatesThePublishedRecordWithItsFileFields(t *testing.T) {
	svc := mediaService(t)
	data := map[string]any{"title": "Logo", "alt": "The logo"}
	for k, v := range fileFields {
		data[k] = v
	}
	rec, err := svc.CreateMedia(context.Background(), "u1", data)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Data["filename"] != "a.png" || rec.CreatedBy != "u1" {
		t.Errorf("upload record = %+v, want its file fields and owner", rec)
	}
}

func TestMedia_UpdateKeepsTheStoredFileFields(t *testing.T) {
	svc := mediaService(t)
	ctx := context.Background()
	data := map[string]any{"title": "Logo"}
	for k, v := range fileFields {
		data[k] = v
	}
	rec, err := svc.CreateMedia(ctx, "u1", data)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.Update(ctx, "media", rec.ID, map[string]any{"title": "Logo 2", "alt": "New", "filename": "hacked.exe", "width": 99})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Data["title"] != "Logo 2" || updated.Data["alt"] != "New" {
		t.Errorf("editable fields not saved: %+v", updated.Data)
	}
	if updated.Data["filename"] != "a.png" || updated.Data["width"] != 2 {
		t.Errorf("file fields changed by an edit: %+v", updated.Data)
	}
}
