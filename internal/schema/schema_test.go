package schema

import (
	"os"
	"strings"
	"testing"
)

func TestLoad_AcceptsTheContractExample(t *testing.T) {
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := Load(data)
	if err != nil {
		t.Fatalf("Load(contract example) returned error: %v", err)
	}
	if _, ok := model.Collections["articles"]; !ok {
		t.Fatal("collection \"articles\" missing from loaded model")
	}
}

func TestLoad_RejectsAModelWithNoCollections(t *testing.T) {
	if _, err := Load([]byte("collections: {}\n")); err == nil {
		t.Fatal("Load(no collections) returned nil error, want an error")
	}
}

func TestLoad_RejectsAnUnknownFieldType(t *testing.T) {
	src := "collections:\n  a:\n    name: A\n    fields:\n      x: {type: colour}\n"
	_, err := Load([]byte(src))
	if err == nil || !strings.Contains(err.Error(), "colour") {
		t.Fatalf("Load(unknown type) error = %v, want an error naming %q", err, "colour")
	}
}

func TestLoad_RejectsNegativeMaxLength(t *testing.T) {
	src := "collections:\n  a:\n    name: A\n    fields:\n      x: {type: text, max_length: -1}\n"
	if _, err := Load([]byte(src)); err == nil {
		t.Fatal("Load(negative max_length) returned nil error, want an error")
	}
}

func TestValidateRecord_RejectsAMissingRequiredField(t *testing.T) {
	model := mustLoad(t)
	errs := model.Collections["articles"].Validate(map[string]any{})
	if !hasError(errs, "title", "required") {
		t.Fatalf("Validate(empty) = %v, want a required error on title", errs)
	}
}

func TestValidateRecord_RejectsAnEmptyRequiredText(t *testing.T) {
	model := mustLoad(t)
	errs := model.Collections["articles"].Validate(map[string]any{"title": ""})
	if !hasError(errs, "title", "required") {
		t.Fatalf("Validate(title=\"\") = %v, want a required error on title", errs)
	}
}

func TestValidateRecord_RejectsTextLongerThanMaxLength(t *testing.T) {
	model := mustLoad(t)
	long := strings.Repeat("x", 161)
	errs := model.Collections["articles"].Validate(map[string]any{"title": long})
	if !hasError(errs, "title", "160") {
		t.Fatalf("Validate(161 chars) = %v, want a length error on title", errs)
	}
}

func TestValidateRecord_RejectsAWrongType(t *testing.T) {
	model := mustLoad(t)
	errs := model.Collections["articles"].Validate(map[string]any{"title": "ok", "featured": "yes"})
	if !hasError(errs, "featured", "boolean") {
		t.Fatalf("Validate(featured=\"yes\") = %v, want a type error on featured", errs)
	}
}

func TestValidateRecord_AcceptsAValidRecord(t *testing.T) {
	model := mustLoad(t)
	errs := model.Collections["articles"].Validate(map[string]any{
		"title":    "Hello",
		"rating":   4.5,
		"featured": true,
	})
	if len(errs) != 0 {
		t.Fatalf("Validate(valid) = %v, want no errors", errs)
	}
}

func TestValidateRecord_IgnoresFieldsOutsideTheModel(t *testing.T) {
	model := mustLoad(t)
	errs := model.Collections["articles"].Validate(map[string]any{"title": "Hello", "unknown": 1})
	if len(errs) != 0 {
		t.Fatalf("Validate(extra field) = %v, want no errors; unknown fields are rejected by the API layer", errs)
	}
}

func mustLoad(t *testing.T) *Model {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func hasError(errs []FieldError, field, contains string) bool {
	for _, e := range errs {
		if e.Field == field && strings.Contains(e.Message, contains) {
			return true
		}
	}
	return false
}
