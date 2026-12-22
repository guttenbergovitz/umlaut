package content_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

func TestTypeNames_SortedAndComplete(t *testing.T) {
	svc := singletonService(t)
	got := svc.TypeNames()
	want := []string{"articles", "media", "settings"} // media is built in (ADR 0049)
	if !slices.Equal(got, want) {
		t.Fatalf("TypeNames() = %v, want %v", got, want)
	}
}

func TestType_ReturnsTheDefinition(t *testing.T) {
	svc := singletonService(t)
	coll, err := svc.Type("settings")
	if err != nil {
		t.Fatal(err)
	}
	if !coll.Singleton {
		t.Error("settings lost its singleton flag")
	}
	if _, ok := coll.Fields["title"]; !ok {
		t.Error("settings lost its title field")
	}
}

func TestType_UnknownIsRefused(t *testing.T) {
	svc := singletonService(t)
	if _, err := svc.Type("nope"); !errors.Is(err, content.ErrUnknownType) {
		t.Fatalf("Type(nope) = %v, want ErrUnknownType", err)
	}
}
