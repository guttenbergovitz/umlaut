package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func assertContains(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("markup lacks %q\n got: %s", w, got)
		}
	}
}

func TestButton_ReferenceClassesAndSubmit(t *testing.T) {
	got := render(t, Button(ButtonProps{Label: "Save", Variant: ButtonPrimary, Submit: true}))
	assertContains(t, got, `class="button button-primary"`, `type="submit"`, `<span>Save</span>`)
}

func TestButton_LinkKeepsButtonClasses(t *testing.T) {
	got := render(t, Button(ButtonProps{Label: "Back", Variant: ButtonSecondary, Href: "/admin/"}))
	assertContains(t, got, `<a class="button button-secondary" href="/admin/">`, `<span>Back</span>`)
}

func TestButton_DefaultVariantIsPrimary(t *testing.T) {
	got := render(t, Button(ButtonProps{Label: "Go"}))
	assertContains(t, got, `class="button button-primary"`, `type="button"`)
}

func TestBadge_ToneModifier(t *testing.T) {
	assertContains(t, render(t, Badge(BadgeProps{Label: "Live", Tone: Success})), `class="badge badge--success"`)
	assertContains(t, render(t, Badge(BadgeProps{Label: "Draft"})), `class="badge"`)
}

func TestAlert_IsAnnouncedAndCarriesIcon(t *testing.T) {
	got := render(t, Alert(AlertProps{Message: "Saved", Classes: " alert-success"}))
	assertContains(t, got, `class="alert alert-success" role="alert"`, `icon icon-alert`, `<p>Saved</p>`)
}

func TestTextField_ErrorsAreLinkedToTheInput(t *testing.T) {
	got := render(t, TextField(TextFieldProps{ID: "title", Caption: "Title", Type: "text", Errors: []string{"Required"}, Help: "Short"}))
	assertContains(t, got,
		`<label class="field-label" for="title">Title</label>`,
		`aria-invalid="true"`,
		`aria-describedby="title-error title-help"`,
		`<ul class="field__errors" id="title-error">`,
		`<p class="field-note field-help" id="title-help">Short</p>`,
	)
}

func TestTextField_NoErrorsNoInvalid(t *testing.T) {
	got := render(t, TextField(TextFieldProps{ID: "slug", Caption: "Slug", Type: "text"}))
	if strings.Contains(got, "aria-invalid") {
		t.Errorf("valid field marked invalid: %s", got)
	}
}

func TestPanel_HeaderMarkup(t *testing.T) {
	got := render(t, Panel(PanelProps{ID: "p1", Title: "Records", Meta: "3"}))
	assertContains(t, got, `<section class="panel" aria-labelledby="p1">`, `<div class="panel-header">`, `<h2 id="p1">Records</h2>`, `<span>3</span>`)
}

func TestDataTable_ScrollWrapperOnlyForUITable(t *testing.T) {
	wrapped := render(t, DataTable(TableProps{Class: "ui-table list", Headers: []string{"Name"}}))
	assertContains(t, wrapped, `<div class="ui-table-scroll">`, `<th scope="col">Name</th>`)
	plain := render(t, DataTable(TableProps{Class: "list", Headers: []string{"Name"}}))
	if strings.Contains(plain, "ui-table-scroll") {
		t.Errorf("plain table wrapped: %s", plain)
	}
}

func TestIcon_KnownAndUnknown(t *testing.T) {
	assertContains(t, iconHTML("crown"), `class='icon icon-crown'`, `viewBox='0 0 24 24'`, `aria-hidden='true'`)
	if iconHTML("no-such-icon") != "" {
		t.Error("unknown icon rendered markup")
	}
}

func TestDocument_LoadsReferenceStylesAndScripts(t *testing.T) {
	got := render(t, Document(DocumentProps{Title: "Login"}))
	assertContains(t, got,
		"<!doctype html>",
		`<html lang="en" data-theme-key="umlaut-theme">`,
		`<link rel="stylesheet" href="/admin/assets/admin.css">`,
		`<link rel="stylesheet" href="/admin/assets/components.css">`,
		`<link rel="stylesheet" href="/admin/assets/editor.css">`,
		`<script src="/admin/assets/admin.js" defer></script>`,
		`<script src="/admin/assets/components.js" defer></script>`,
		"<title>Login · Umlaut</title>",
	)
}

func TestShell_LayoutPaletteAndThemes(t *testing.T) {
	nav := []NavGroup{{Heading: "Content", Icon: "file", Active: true, Items: []NavLink{{Label: "Posts", Href: "/admin/posts", Icon: "file", Active: true}}}}
	got := render(t, Shell(ShellProps{
		Title:   "Posts",
		Nav:     nav,
		Account: NavLink{Label: "My account", Href: "/admin/account", Icon: "user"},
		CSRF:    "tok",
	}))
	assertContains(t, got,
		`<div class="admin-shell">`,
		`<aside class="admin-sidebar">`,
		`<nav aria-label="Administration">`,
		`data-nav-group="content" data-nav-active`,
		`<a class="nav-link active" href="/admin/posts"`,
		`aria-current="page"`,
		`<input type="hidden" name="csrf_token" value="tok">`,
		`<div class="admin-workspace">`,
		`<main class="admin-main">`,
		`id='command-palette'`,
		`data-theme-choice="royal"`,
		`data-theme-choice="dark"`,
		`data-theme-choice="light"`,
	)
}

func TestShell_NoSignOutWithoutCSRF(t *testing.T) {
	got := render(t, Shell(ShellProps{Title: "x"}))
	if strings.Contains(got, `action="/admin/logout"`) {
		t.Error("sign-out form rendered without a session token")
	}
}

func TestShell_BodyIsNotRenderedTwice(t *testing.T) {
	got := render(t, Shell(ShellProps{Title: "x", Body: Badge(BadgeProps{Label: "only"})}))
	if n := strings.Count(got, "only</span>"); n != 1 {
		t.Errorf("body rendered %d times", n)
	}
}

func TestTextField_ReadOnlyAttribute(t *testing.T) {
	got := render(t, TextField(TextFieldProps{ID: "code", Caption: "Code", Type: "text", ReadOnly: true}))
	assertContains(t, got, `readonly`)
}

func TestSelectField_OptionsAndSelectedValue(t *testing.T) {
	got := render(t, SelectField(SelectFieldProps{ID: "color", Caption: "Colour", Value: "red", Options: []string{"red", "blue"}}))
	assertContains(t, got, `<select id="color" name="color" class="ui-select"`, `<option value="red" selected>red</option>`, `<option value="blue">blue</option>`)
}

func TestCheckboxField_PresenceMarkerAndChecked(t *testing.T) {
	got := render(t, CheckboxField(CheckboxFieldProps{ID: "live", Caption: "Live", Checked: true}))
	assertContains(t, got, `<input type="hidden" name="live_present" value="true">`, `<input type="checkbox" id="live" name="live" value="true" checked>`)
}
