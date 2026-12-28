package content

import (
	"context"
	"errors"
	"testing"
)

func TestMergeValues_FollowsRFC7396RulesAndClones(t *testing.T) {
	base := map[string]any{
		"keep":   "yes",
		"gone":   "soon",
		"nested": map[string]any{"a": float64(1), "b": float64(2)},
		"list":   []any{"old1", "old2"},
	}
	patch := map[string]any{
		"gone":   nil,
		"nested": map[string]any{"b": float64(9), "c": "new"},
		"list":   []any{"only"},
	}
	out := mergeValues(base, patch)

	if out["keep"] != "yes" {
		t.Errorf("kept key lost: %v", out["keep"])
	}
	if _, exists := out["gone"]; exists {
		t.Errorf("null value did not remove key: %v", out)
	}
	nested := out["nested"].(map[string]any)
	if nested["a"] != float64(1) || nested["b"] != float64(9) || nested["c"] != "new" {
		t.Errorf("nested object not merged recursively: %v", nested)
	}
	list := out["list"].([]any)
	if len(list) != 1 || list[0] != "only" {
		t.Errorf("array was not replaced whole: %v", list)
	}

	// Mutating merged output must never mutate inputs (alias safety).
	nested["a"] = float64(777)
	list[0] = "changed"
	if base["nested"].(map[string]any)["a"] != float64(1) {
		t.Error("mergeValues aliased base nested map")
	}
	if patch["list"].([]any)[0] != "only" {
		t.Error("mergeValues aliased patch list")
	}
}

func TestMergePatch_AppliesUnderRevisionPinAndKeepsStoredRecordOnRefusal(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Original title", "summary": "Keep summary"})
	if err != nil {
		t.Fatal(err)
	}
	typ, id := "articles", rec.ID

	seq, err := svc.DraftRevision(ctx, typ, id)
	if err != nil {
		t.Fatal(err)
	}
	pinned := ExpectRevision(ctx, seq)
	updated, err := svc.MergePatch(pinned, typ, id, map[string]any{"title": "Patched title"})
	if err != nil {
		t.Fatalf("MergePatch: %v", err)
	}
	if updated.Data["title"] != "Patched title" || updated.Data["summary"] != "Keep summary" {
		t.Fatalf("merged data = %v", updated.Data)
	}
	if updated.Claims != nil {
		t.Errorf("stored record returned with Claims attached: %v", updated.Claims)
	}

	// Stale pin refused and changes nothing.
	if _, staleErr := svc.MergePatch(ExpectRevision(ctx, seq), typ, id, map[string]any{"title": "Stale"}); !errors.Is(staleErr, ErrRevisionMismatch) {
		t.Fatalf("stale MergePatch error = %v, want ErrRevisionMismatch", err)
	}

	// Failing model validation leaves the stored draft untouched.
	if _, nullErr := svc.MergePatch(ctx, typ, id, map[string]any{"title": nil}); nullErr == nil {
		t.Fatal("null on required title succeeded")
	} else {
		var verr *ValidationError
		if !errors.As(nullErr, &verr) {
			t.Errorf("null title error type = %T, want *ValidationError", err)
		}
	}
	if _, fieldErr := svc.MergePatch(ctx, typ, id, map[string]any{"not_a_field": "x"}); fieldErr == nil {
		t.Fatal("unknown field in merge patch succeeded")
	}

	stored, err := svc.Get(ctx, typ, id, false)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Data["title"] != "Patched title" || stored.Data["summary"] != "Keep summary" {
		t.Errorf("refused patches changed stored record: %v", stored.Data)
	}
}
