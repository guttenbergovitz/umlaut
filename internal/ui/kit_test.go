package ui_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

func html(t *testing.T, comp templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := comp.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestButton_KindAndEscapedLabel(t *testing.T) {
	got := html(t, ui.Button(ui.ButtonProps{Label: "<b>Save</b>", Kind: ui.ButtonPrimary, Type: "submit"}))
	want := `<button type="submit" class="ui-button ui-button--primary">&lt;b&gt;Save&lt;/b&gt;</button>`
	if got != want {
		t.Fatalf("button =\n%s\nwant\n%s", got, want)
	}
}

func TestButton_LinkWhenHrefGiven(t *testing.T) {
	got := html(t, ui.Button(ui.ButtonProps{Label: "New", Kind: ui.ButtonSecondary, Href: "/admin/articles/new"}))
	if !strings.HasPrefix(got, `<a href="/admin/articles/new" class="ui-button ui-button--secondary"`) {
		t.Fatalf("link button = %s", got)
	}
}

func TestAlert_ToneSetsRole(t *testing.T) {
	got := html(t, ui.Alert(ui.AlertProps{Tone: ui.Danger, Title: "Not saved", Message: "Slug is taken."}))
	if !strings.Contains(got, `role="alert"`) || !strings.Contains(got, "ui-alert--danger") || !strings.Contains(got, "Slug is taken.") {
		t.Fatalf("alert = %s", got)
	}
}

func TestField_ErrorIsLinkedToInput(t *testing.T) {
	got := html(t, ui.Field(ui.FieldProps{Name: "title", Label: "Title", Value: "", Error: "is required"}))
	for _, want := range []string{`for="title"`, `id="title"`, `aria-invalid="true"`, `aria-describedby="title-error"`, `id="title-error"`, "is required"} {
		if !strings.Contains(got, want) {
			t.Fatalf("field missing %q in %s", want, got)
		}
	}
}

func TestTable_EmptyStateAndCells(t *testing.T) {
	empty := html(t, ui.Table(ui.TableProps{Columns: []string{"Title"}}))
	if !strings.Contains(empty, "No records") {
		t.Fatalf("empty table = %s", empty)
	}
	full := html(t, ui.Table(ui.TableProps{Columns: []string{"Title"}, Rows: []ui.Row{{Cells: []ui.Cell{{Text: "Hi", Href: "/x"}}}}}))
	if !strings.Contains(full, `<a href="/x">Hi</a>`) {
		t.Fatalf("table = %s", full)
	}
}

func TestShell_ThemeOnRootElement(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		got := html(t, ui.Shell(ui.ShellProps{Title: "Articles", Theme: theme, Nav: []ui.NavItem{{Label: "Articles", Href: "/admin/articles", Active: true}}}))
		if !strings.Contains(got, `data-theme="`+theme+`"`) {
			t.Fatalf("%s theme missing on root: %.120s", theme, got)
		}
		if !strings.Contains(got, `aria-current="page"`) {
			t.Fatalf("active nav lacks aria-current")
		}
	}
	auto := html(t, ui.Shell(ui.ShellProps{Title: "Home"}))
	if strings.Contains(auto, "data-theme=") {
		t.Fatal("auto theme must not fix data-theme; the head script follows the system")
	}
}

func TestTokens_CopyMatchesSharedSource(t *testing.T) {
	src := os.Getenv("UMLAUT_UI_TOKENS")
	if src == "" {
		src = filepath.Join("..", "..", "..", "guttenbergovitz-ui", "tokens", "tokens.css")
	}
	want, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("shared tokens not present (%v); set UMLAUT_UI_TOKENS to check", err)
	}
	got, err := os.ReadFile(filepath.Join("assets", "tokens.css"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("internal/ui/assets/tokens.css is stale; run task ui:tokens")
	}
}
