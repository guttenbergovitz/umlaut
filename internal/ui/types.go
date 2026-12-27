// Package ui is the admin UI kit. It renders the same markup and loads the same stylesheets and
// scripts as the reference admin, so the two look and behave alike (ADR 0018). It imports no
// domain or admin package (ADR 0017); callers pass plain values.
package ui

import "github.com/a-h/templ"

// ButtonVariant is the emphasis of a button, as the reference's button-* classes.
type ButtonVariant string

const (
	ButtonPrimary   ButtonVariant = "primary"
	ButtonSecondary ButtonVariant = "secondary"
	ButtonDanger    ButtonVariant = "danger"
)

// Tone is the colour of a badge. Neutral has no modifier class.
type Tone string

const (
	Neutral Tone = ""
	Accent  Tone = "accent"
	Success Tone = "success"
	Danger  Tone = "danger"
)

// ButtonProps describes a button, or a link styled as one when Href is set.
type ButtonProps struct {
	Label    string
	Variant  ButtonVariant
	Symbol   string
	Submit   bool
	Disabled bool
	Href     string
}

// BadgeProps describes a short status label.
type BadgeProps struct {
	Label string
	Tone  Tone
}

// AlertProps describes an alert. Classes are trusted modifiers appended to "alert".
type AlertProps struct {
	Message string
	Classes string
}

// TextFieldProps describes a labelled text input with help and errors, as the reference fields.
// FileFieldProps is a labelled file input. Accept lists the MIME types the browser offers.
type FileFieldProps struct {
	ID       string
	Caption  string
	Accept   string
	Classes  string
	Help     string
	Required bool
	// SubmitOnChoice makes the form send as soon as a file is chosen (the media upload, ADR 0049).
	SubmitOnChoice bool
}

type TextFieldProps struct {
	ID       string
	Caption  string
	Type     string
	Value    string
	Classes  string
	Help     string
	Errors   []string
	Required bool
	ReadOnly bool
}

// StatItem is one figure of a stat grid. Note is optional.
type StatItem struct {
	Label string
	Value string
	Note  string
}

// StatGridProps describes a quiet strip of figures, labelled for assistive technology.
type StatGridProps struct {
	Label string
	Items []StatItem
}

// TextAreaFieldProps describes a labelled multi-line input. Rows sets the visible height; zero
// means the kit default of six.
type TextAreaFieldProps struct {
	ID       string
	Caption  string
	Value    string
	Rows     int
	Classes  string
	Help     string
	Errors   []string
	ReadOnly bool
}

// SelectFieldProps describes a labelled select. An empty option is always first, so a field can
// be left unset. Options are the choices in display order.
type SelectFieldProps struct {
	ID      string
	Caption string
	Value   string
	Options []string
	// Label gives the text of an option; nil shows the value itself.
	Label  func(value string) string
	Errors []string
	Help   string
}

// CheckboxFieldProps describes a labelled checkbox. Like the reference, it sends a presence
// marker so an unchecked box is saved as false rather than left out.
type CheckboxFieldProps struct {
	ID       string
	Caption  string
	Checked  bool
	Disabled bool
}

// PanelProps describes a titled panel. Body is trusted markup from the caller.
type PanelProps struct {
	ID    string
	Title string
	Meta  string
	Body  templ.Component
}

// TableProps describes a data table. Body is the trusted row markup from the caller.
type TableProps struct {
	Class   string
	Headers []string
	Body    templ.Component
}

// NavLink is one destination in the sidebar.
type NavLink struct {
	Label  string
	Href   string
	Icon   string
	Active bool
}

// NavGroup is a collapsible group of destinations in the sidebar.
type NavGroup struct {
	Heading string
	Icon    string
	Active  bool
	Items   []NavLink
}

// DocumentProps describes the bare page: head, stylesheets, scripts and body.
type DocumentProps struct {
	Title string
	Body  templ.Component
	// Theme fixes the colour theme on the page root: royal, dark or light. Empty leaves it to the
	// theme toggle and the stored choice.
	Theme string
}

// CatalogueProps describes the component catalogue page. Theme is as in DocumentProps.
type CatalogueProps struct {
	Theme string
}

// ShellProps describes a signed-in page: sidebar navigation, top bar and content. CSRF is the
// session token for the sign-out form; an empty token leaves the footer without it.
type ShellProps struct {
	Title   string
	Nav     []NavGroup
	Account NavLink
	CSRF    string
	Body    templ.Component
}

// LoginProps describes the sign-in page. Error is shown above the form; Body is the caller's form.
type LoginProps struct {
	Eyebrow string
	Heading string
	Intro   string
	Error   string
	Body    templ.Component
	Footer  string
}

// ActionButtonProps describes a submit button that sends the form to its own action, with a name
// and value the server reads. It does the job of an operation on one part of a form.
type ActionButtonProps struct {
	Label      string
	Variant    ButtonVariant
	Name       string
	Value      string
	FormAction string
	Disabled   bool
}
