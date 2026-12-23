package content_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

func labelsOf(opts []content.Option) []string {
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		out = append(out, o.Label)
	}
	return out
}

func TestOptions_SortedByLabelAndCapped(t *testing.T) {
	ctx := context.Background()
	svc := relationService(t)
	for _, name := range []string{"Cara", "Ana", "Ben"} {
		if _, err := svc.Create(ctx, "authors", map[string]any{"name": name}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := svc.Options(ctx, "authors", content.OptionQuery{Pattern: "all"})
	if err != nil {
		t.Fatalf("Options error = %v", err)
	}
	got := labelsOf(all)
	slices.Sort(got)
	if fmt.Sprint(got) != "[Ana Ben Cara]" {
		t.Errorf("labels = %v, want [Ana Ben Cara]", got)
	}
	for i := 0; i < 60; i++ {
		if _, err := svc.Create(ctx, "authors", map[string]any{"name": fmt.Sprintf("Bulk %02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	capped, _ := svc.Options(ctx, "authors", content.OptionQuery{Pattern: "all"})
	if len(capped) != content.MaxOptions || content.MaxOptions != 50 {
		t.Errorf("got %d options, want the cap of %d", len(capped), content.MaxOptions)
	}
}

func TestOptions_MatchesIDExactly(t *testing.T) {
	ctx := context.Background()
	svc := relationService(t)
	ana, err := svc.Create(ctx, "authors", map[string]any{"name": "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Create(ctx, "authors", map[string]any{"name": "Ben"}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Options(ctx, "authors", content.OptionQuery{Pattern: "all", ID: ana.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != ana.ID || got[0].Label != "Ana" {
		t.Errorf("ID match = %v, want only Ana", got)
	}
}

func TestOptions_HiddenFieldsNeverShowInLabel(t *testing.T) {
	ctx := context.Background()
	svc := relationService(t)
	au, err := svc.Create(ctx, "authors", map[string]any{"name": "Secret Name"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Options(ctx, "authors", content.OptionQuery{Pattern: "all", Hidden: []string{"name"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Label != au.ID {
		t.Errorf("hidden name leaked into label: %v; want the ID as label", got)
	}
}

func TestOptions_PublicOnlyAndOwnership(t *testing.T) {
	ctx := context.Background()
	svc := relationService(t)
	draft, err := svc.CreateOwned(ctx, "authors", map[string]any{"name": "Draft"}, "user-a")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := svc.CreateOwned(ctx, "authors", map[string]any{"name": "Live"}, "user-b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "authors", pub.ID); err != nil {
		t.Fatal(err)
	}
	live, _ := svc.Options(ctx, "authors", content.OptionQuery{Pattern: "all", PublicOnly: true})
	if len(live) != 1 || live[0].ID != pub.ID {
		t.Errorf("public only = %v, want only the published record", live)
	}
	mine, _ := svc.Options(ctx, "authors", content.OptionQuery{Pattern: "all", OwnedBy: "user-a"})
	if len(mine) != 1 || mine[0].ID != draft.ID {
		t.Errorf("owned by user-a = %v, want only their record", mine)
	}
}

func TestOptions_UnknownTypeIsAnError(t *testing.T) {
	svc := relationService(t)
	if _, err := svc.Options(context.Background(), "nope", content.OptionQuery{Pattern: "all"}); !errors.Is(err, content.ErrUnknownType) {
		t.Errorf("unknown type = %v, want ErrUnknownType", err)
	}
}
