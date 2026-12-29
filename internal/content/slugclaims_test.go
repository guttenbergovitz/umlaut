package content

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// A claim in storage holds even when the application check is bypassed (ADR 0039, umlaut-10w).
func TestSlugClaim_RefusesAValueHeldInStorage(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if _, err := s.Create(ctx, "articles", map[string]any{"title": "A", "url_name": "taken"}); err != nil {
		t.Fatal(err)
	}
	// A second process could have written this record between the application check and the write.
	rival, err := s.repo.Insert(ctx, Record{Type: "articles", Data: map[string]any{"title": "B"}})
	if err != nil {
		t.Fatal(err)
	}
	rival.Data = map[string]any{"title": "B", "url_name": "taken"}
	_, err = s.storeData(ctx, "articles", s.model.Collections["articles"], rival, rival.Data)
	var verr *ValidationError
	if !errors.As(err, &verr) || len(verr.Errors) != 1 || verr.Errors[0].Field != "url_name" {
		t.Fatalf("claim = %v, want a validation error on url_name", err)
	}
}

// Duplicates left by a race are reported at start-up, and only one record keeps the value.
func TestClaimExisting_ReportsDuplicatesLeftByARace(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	for i := 0; i < 2; i++ {
		if _, err := s.repo.Insert(ctx, Record{Type: "articles", Data: map[string]any{"title": "Dup", "url_name": "dup"}}); err != nil {
			t.Fatal(err)
		}
	}
	conflicts, err := s.ClaimExisting(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 || !strings.Contains(conflicts[0], "url_name is already claimed") {
		t.Fatalf("conflicts = %v, want one url_name line", conflicts)
	}
	probe, err := s.repo.Insert(ctx, Record{Type: "articles", Data: map[string]any{"title": "Probe"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.repo.SetSlugClaims(ctx, "articles", probe.ID, map[string]string{"url_name": "dup"}); !errors.Is(err, ErrSlugClaimed) {
		t.Fatalf("probe claim = %v, want the value still held", err)
	}
}

// Deleting a record frees its slug for a new record.
func TestSlugClaim_IsReleasedWhenTheRecordIsDeleted(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	a, err := s.Create(ctx, "articles", map[string]any{"title": "A", "url_name": "reuse"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "articles", a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, "articles", map[string]any{"title": "B", "url_name": "reuse"}); err != nil {
		t.Fatalf("create after delete = %v, want the slug free", err)
	}
}
