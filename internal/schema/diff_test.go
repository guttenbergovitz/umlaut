package schema

import (
	"strings"
	"testing"
)

func model(t *testing.T, yaml string) *Model {
	t.Helper()
	m, err := Load([]byte("collections:\n" + yaml))
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	return m
}

const base = `  articles:
    name: Articles
    fields:
      title:
        type: text
        max_length: 100
      status:
        type: select
        options: [draft, live]
`

func messages(changes []Change) string {
	parts := make([]string, 0, len(changes))
	for _, c := range changes {
		parts = append(parts, c.Message)
	}
	return strings.Join(parts, " | ")
}

func TestDiff_IdenticalModelsHaveNoChanges(t *testing.T) {
	if got := Diff(model(t, base), model(t, base)); len(got) != 0 {
		t.Fatalf("Diff of identical models = %v", got)
	}
}

func TestDiff_RemovedCollectionAndFieldAreBreaking(t *testing.T) {
	old := model(t, base+`  pages:
    name: Pages
    fields:
      slug:
        type: slug
`)
	got := Diff(old, model(t, base))
	for _, c := range got {
		if !c.Breaking {
			t.Fatalf("%q should be breaking", c.Message)
		}
	}
	if !strings.Contains(messages(got), "collection pages removed") {
		t.Fatalf("missing collection removal in %q", messages(got))
	}
}

func TestDiff_FieldRemovedIsBreaking(t *testing.T) {
	old := model(t, base)
	shorter := model(t, strings.Replace(base, "      status:\n        type: select\n        options: [draft, live]\n", "", 1))
	got := Diff(old, shorter)
	if len(got) != 1 || !got[0].Breaking || got[0].Message != "field articles.status removed" {
		t.Fatalf("Diff = %+v", got)
	}
}

func TestDiff_TypeChangeIsBreaking(t *testing.T) {
	changed := strings.Replace(base, "        type: text\n", "        type: number\n", 1)
	got := Diff(model(t, base), model(t, changed))
	if len(got) != 1 || !got[0].Breaking || got[0].Message != "field articles.title changed type text -> number" {
		t.Fatalf("Diff = %+v", got)
	}
}

func TestDiff_NewRequiredFieldIsBreakingNewOptionalIsNot(t *testing.T) {
	required := model(t, base+"      rank:\n        type: number\n        required: true\n")
	optional := model(t, base+"      rank:\n        type: number\n")
	if got := Diff(model(t, base), required); len(got) != 1 || !got[0].Breaking {
		t.Fatalf("new required field = %+v, want one breaking change", got)
	}
	if got := Diff(model(t, base), optional); len(got) != 1 || got[0].Breaking {
		t.Fatalf("new optional field = %+v, want one non-breaking change", got)
	}
}

func TestDiff_BecomingRequiredIsBreakingEasingIsNot(t *testing.T) {
	required := strings.Replace(base, "        max_length: 100\n", "        max_length: 100\n        required: true\n", 1)
	if got := Diff(model(t, base), model(t, required)); len(got) != 1 || !got[0].Breaking {
		t.Fatalf("becoming required = %+v", got)
	}
	if got := Diff(model(t, required), model(t, base)); len(got) != 1 || got[0].Breaking {
		t.Fatalf("stopping being required = %+v, want one non-breaking change", got)
	}
}

func TestDiff_MaxLengthTighteningIsBreakingLoosening(t *testing.T) {
	shorter := strings.Replace(base, "max_length: 100", "max_length: 50", 1)
	unlimited := strings.Replace(base, "        max_length: 100\n", "", 1)
	if got := Diff(model(t, base), model(t, shorter)); len(got) != 1 || !got[0].Breaking {
		t.Fatalf("tightening = %+v", got)
	}
	if got := Diff(model(t, base), model(t, unlimited)); len(got) != 1 || got[0].Breaking {
		t.Fatalf("removing the limit = %+v, want non-breaking", got)
	}
	if got := Diff(model(t, base), model(t, unlimited)); len(got) != 1 {
		t.Fatalf("removing the limit = %+v", got)
	}
}

func TestDiff_SelectOptions(t *testing.T) {
	fewer := strings.Replace(base, "[draft, live]", "[draft]", 1)
	more := strings.Replace(base, "[draft, live]", "[draft, live, archived]", 1)
	if got := Diff(model(t, base), model(t, fewer)); len(got) != 1 || !got[0].Breaking {
		t.Fatalf("removed option = %+v", got)
	}
	if got := Diff(model(t, base), model(t, more)); len(got) != 1 || got[0].Breaking {
		t.Fatalf("added option = %+v, want one non-breaking change", got)
	}
}

func TestDiff_IsOrderedAndDeterministic(t *testing.T) {
	old := model(t, base)
	changed := strings.Replace(base, "        type: text\n", "        type: number\n", 1)
	changed = strings.Replace(changed, "[draft, live]", "[draft]", 1)
	first := messages(Diff(old, model(t, changed)))
	for i := 0; i < 20; i++ {
		if again := messages(Diff(old, model(t, changed))); again != first {
			t.Fatalf("order changed between runs: %q vs %q", first, again)
		}
	}
}
