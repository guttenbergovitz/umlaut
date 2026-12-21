// Package ui is the admin UI kit: templ components, layout and static assets. It imports no
// domain or admin package (ADR 0017); callers pass plain values.
package ui

import "github.com/a-h/templ"

// Tone colours a badge or an alert.
type Tone string

const (
	Neutral Tone = "neutral"
	Accent  Tone = "accent"
	Success Tone = "success"
	Danger  Tone = "danger"
	Info    Tone = "info"
)

// ButtonKind chooses a button's emphasis.
type ButtonKind string

const (
	ButtonPrimary   ButtonKind = "primary"
	ButtonSecondary ButtonKind = "secondary"
	ButtonDanger    ButtonKind = "danger"
	ButtonGhost     ButtonKind = "ghost"
)

// ButtonProps describes a button, or a link styled as one when Href is set.
type ButtonProps struct {
	Label    string
	Kind     ButtonKind
	Type     string
	Href     string
	Disabled bool
}

// AlertProps describes a validation or status message.
type AlertProps struct {
	Tone    Tone
	Title   string
	Message string
}

// BadgeProps describes a short status label.
type BadgeProps struct {
	Label string
	Tone  Tone
}

// FieldProps describes a labelled text input with help and an error.
type FieldProps struct {
	Name     string
	Label    string
	Type     string
	Value    string
	Help     string
	Error    string
	Required bool
}

// Cell is one table cell; a link when Href is set.
type Cell struct {
	Text string
	Href string
}

// Row is one table row.
type Row struct {
	Cells []Cell
}

// TableProps describes a data table.
type TableProps struct {
	Columns []string
	Rows    []Row
}

// NavItem is one sidebar destination.
type NavItem struct {
	Label  string
	Href   string
	Active bool
}

// ShellProps describes the page frame: head, sidebar, top bar and content.
type ShellProps struct {
	Title string
	Theme string
	Nav   []NavItem
	Body  templ.Component
}
