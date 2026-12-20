package schema

import (
	"strings"
	"testing"
)

func modelWith(t *testing.T, field string) *Model {
	t.Helper()
	m, err := Load([]byte("collections:\n  items:\n    name: Items\n    fields:\n      f:\n" + field))
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	return m
}

func validateF(t *testing.T, field string, value any) []FieldError {
	t.Helper()
	return modelWith(t, field).Collections["items"].Validate(map[string]any{"f": value})
}

func TestLoad_AcceptsTheNewFieldKinds(t *testing.T) {
	cases := []string{
		"        type: select\n        options: [draft, live]\n",
		"        type: date\n",
		"        type: datetime\n",
		"        type: slug\n",
	}
	for _, c := range cases {
		if _, err := Load([]byte("collections:\n  items:\n    name: Items\n    fields:\n      f:\n" + c)); err != nil {
			t.Errorf("Load(%q) error = %v", c, err)
		}
	}
}

func TestLoad_SelectNeedsOptions(t *testing.T) {
	_, err := Load([]byte("collections:\n  items:\n    name: Items\n    fields:\n      f:\n        type: select\n"))
	if err == nil || !strings.Contains(err.Error(), "options") {
		t.Fatalf("Load(select without options) error = %v, want an error naming options", err)
	}
}

func TestSelect_AcceptsOnlyListedOptions(t *testing.T) {
	field := "        type: select\n        options: [draft, live]\n"
	if errs := validateF(t, field, "live"); len(errs) != 0 {
		t.Fatalf("listed option refused: %v", errs)
	}
	errs := validateF(t, field, "archived")
	if len(errs) != 1 || errs[0].Message != "is not one of the options" {
		t.Fatalf("unlisted option errors = %v", errs)
	}
	errs = validateF(t, field, 3)
	if len(errs) != 1 || errs[0].Message != "expected a string" {
		t.Fatalf("non-string errors = %v", errs)
	}
}

func TestDate_AcceptsOnlyCalendarDates(t *testing.T) {
	field := "        type: date\n"
	if errs := validateF(t, field, "2026-12-20"); len(errs) != 0 {
		t.Fatalf("valid date refused: %v", errs)
	}
	for _, bad := range []any{"2026-13-40", "2026-12-20T10:00:00Z", "20.12.2026", 20261220} {
		errs := validateF(t, field, bad)
		if len(errs) != 1 || errs[0].Message != "expected a date (YYYY-MM-DD)" {
			t.Errorf("date %v errors = %v", bad, errs)
		}
	}
}

func TestDatetime_AcceptsOnlyUTCTimestamps(t *testing.T) {
	field := "        type: datetime\n"
	if errs := validateF(t, field, "2026-12-20T10:00:00Z"); len(errs) != 0 {
		t.Fatalf("valid UTC datetime refused: %v", errs)
	}
	for _, bad := range []string{"2026-12-20T10:00:00+02:00", "2026-12-20 10:00", "2026-12-20", "soon"} {
		errs := validateF(t, field, bad)
		if len(errs) != 1 || errs[0].Message != "expected a UTC datetime (RFC 3339, ending in Z)" {
			t.Errorf("datetime %q errors = %v", bad, errs)
		}
	}
}

func TestSlug_AcceptsLowercaseHyphenatedWords(t *testing.T) {
	field := "        type: slug\n"
	if errs := validateF(t, field, "hello-world-2"); len(errs) != 0 {
		t.Fatalf("valid slug refused: %v", errs)
	}
	for _, bad := range []string{"Hello", "hello world", "-hello", "hello-", "a--b", "a_b"} {
		errs := validateF(t, field, bad)
		if len(errs) != 1 || errs[0].Message != "expected a slug (lowercase letters, digits and single hyphens)" {
			t.Errorf("slug %q errors = %v", bad, errs)
		}
	}
}

func TestSlug_RespectsMaxLength(t *testing.T) {
	field := "        type: slug\n        max_length: 5\n"
	if errs := validateF(t, field, "abcde"); len(errs) != 0 {
		t.Fatalf("slug at the limit refused: %v", errs)
	}
	errs := validateF(t, field, "abcdef")
	if len(errs) != 1 || errs[0].Message != "is longer than 5 characters" {
		t.Fatalf("over-length slug errors = %v", errs)
	}
}
