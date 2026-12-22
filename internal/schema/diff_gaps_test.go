package schema

import (
	"strconv"
	"strings"
	"testing"
)

// breakingFor diffs two models that share the authors collection and returns the breaking messages.
func breakingFor(t *testing.T, oldArticles, newArticles string) []string {
	t.Helper()
	const authors = "  authors:\n    name: Authors\n    fields:\n      name:\n        type: text\n" +
		"      role:\n        type: select\n        options: [editor, admin]\n"
	old := model(t, authors+"  articles:\n    name: Articles\n    fields:\n"+oldArticles)
	now := model(t, authors+"  articles:\n    name: Articles\n    fields:\n"+newArticles)
	var out []string
	for _, c := range Diff(old, now) {
		if c.Breaking {
			out = append(out, c.Message)
		}
	}
	return out
}

func wantBreaking(t *testing.T, got []string, substr string) {
	t.Helper()
	for _, m := range got {
		if strings.Contains(m, substr) {
			return
		}
	}
	t.Errorf("breaking changes = %v, want one containing %q", got, substr)
}

func wantNoBreaking(t *testing.T, got []string) {
	t.Helper()
	if len(got) != 0 {
		t.Errorf("breaking changes = %v, want none", got)
	}
}

// A relation that names another collection, or holds one value instead of a list, stores
// different data, so changing those is breaking (umlaut-875).
func TestDiffGaps_RelationTargetAndMultipleAreBreaking(t *testing.T) {
	const rel = "      author:\n        type: relation\n        to: authors\n"
	wantBreaking(t, breakingFor(t, rel, rel+"        multiple: true\n"), "author")
	wantBreaking(t, breakingFor(t, rel+"        multiple: true\n", rel), "author")

	const toAuthors = "      author:\n        type: relation\n        to: authors\n"
	wantBreaking(t, breakingFor(t, toAuthors, "      author:\n        type: relation\n        to: articles\n"), "author")
}

// A list field becoming a single value, or the reverse, changes the stored shape.
func TestDiffGaps_RepeatableIsBreaking(t *testing.T) {
	const tags = "      tags:\n        type: text\n"
	wantBreaking(t, breakingFor(t, tags, "      tags:\n        type: text\n        repeatable: true\n"), "tags")
	wantBreaking(t, breakingFor(t, "      tags:\n        type: text\n        repeatable: true\n", tags), "tags")
}

// A cap on the length of a list: adding or lowering it is breaking, lifting it is not.
func TestDiffGaps_MaxItemsCapOnlyBreaksWhenTightened(t *testing.T) {
	list := func(max int) string {
		return "      tags:\n        type: text\n        repeatable: true\n        max_items: " + strconv.Itoa(max) + "\n"
	}
	wantBreaking(t, breakingFor(t, "      tags:\n        type: text\n        repeatable: true\n", list(5)), "tags")
	wantBreaking(t, breakingFor(t, list(5), list(3)), "tags")
	wantNoBreaking(t, breakingFor(t, list(5), list(10)))
	wantNoBreaking(t, breakingFor(t, list(5), "      tags:\n        type: text\n        repeatable: true\n"))
}

// A collection that becomes a singleton can no longer hold more than one record.
func TestDiffGaps_BecomingASingletonIsBreaking(t *testing.T) {
	old := model(t, "  settings:\n    name: Settings\n    fields:\n      site:\n        type: text\n")
	now := model(t, "  settings:\n    name: Settings\n    singleton: true\n    fields:\n      site:\n        type: text\n")
	var breaking []string
	for _, c := range Diff(old, now) {
		if c.Breaking {
			breaking = append(breaking, c.Message)
		}
	}
	wantBreaking(t, breaking, "settings")
	back := Diff(now, old)
	for _, c := range back {
		if c.Breaking {
			t.Errorf("leaving the singleton is %q, want not breaking", c.Message)
		}
	}
}

// Changing the rule a relation must meet changes which stored records are valid.
func TestDiffGaps_RelationFilterChangeIsBreaking(t *testing.T) {
	old := "      author:\n        type: relation\n        to: authors\n        filter:\n          role: editor\n"
	now := "      author:\n        type: relation\n        to: authors\n        filter:\n          role: admin\n"
	wantBreaking(t, breakingFor(t, old, now), "author")
}

// A block type removed from a blocks field makes stored blocks invalid; a new one does not.
func TestDiffGaps_BlockTypeRemovedIsBreaking(t *testing.T) {
	two := "      body:\n        type: blocks\n        repeatable: true\n        blocks:\n" +
		"          text:\n            fields:\n              body:\n                type: textarea\n" +
		"          image:\n            fields:\n              src:\n                type: text\n"
	one := "      body:\n        type: blocks\n        repeatable: true\n        blocks:\n" +
		"          text:\n            fields:\n              body:\n                type: textarea\n"
	wantBreaking(t, breakingFor(t, two, one), "image")
	wantNoBreaking(t, breakingFor(t, one, two))
}

// A required field added inside a group or a block is breaking, as it is at the top level.
func TestDiffGaps_NestedRequiredFieldIsBreaking(t *testing.T) {
	group := func(extra string) string {
		return "      seo:\n        type: group\n        repeatable: true\n        fields:\n          title:\n            type: text\n" + extra
	}
	wantBreaking(t, breakingFor(t, group(""), group("          desc:\n            type: text\n            required: true\n")), "seo.desc")
}
