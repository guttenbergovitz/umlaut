package content

import (
	"slices"
	"testing"
)

func TestPrunePlan_KeepsTheLatestPublishedRevision(t *testing.T) {
	// The oldest revision is the only published one; it must survive pruning.
	published := make([]bool, MaxRevisions+2)
	published[0] = true
	got := PrunePlan(published)
	want := []int{1}
	if !slices.Equal(got, want) {
		t.Fatalf("PrunePlan = %v, want %v", got, want)
	}
}

func TestPrunePlan_NothingToDropUnderTheLimit(t *testing.T) {
	if got := PrunePlan(make([]bool, MaxRevisions)); got != nil {
		t.Fatalf("PrunePlan under the limit = %v, want none", got)
	}
}
