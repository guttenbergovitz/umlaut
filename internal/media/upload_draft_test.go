package media_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// An upload is a draft: the public cannot read the record or its original until an editor publishes it.
func TestUpload_CreatesADraftThatIsNotPublic(t *testing.T) {
	e := newDerivEnv(t, 2, nil)
	rec, err := e.svc.Upload(context.Background(), "u1", "Logo", "logo.png", smallPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Published {
		t.Error("upload returned a published record, want a draft")
	}
	if _, err := e.content.Get(context.Background(), schema.MediaType, rec.ID, true); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("public read of a fresh upload = %v, want not found", err)
	}
	if got := getWith(e, "/media/"+rec.ID+"/original.png", nil); got.Code != http.StatusNotFound {
		t.Errorf("public original of a fresh upload = %d, want 404", got.Code)
	}
}
