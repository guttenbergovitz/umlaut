package ui

import (
	"maps"
	"slices"
	"strings"
)

// iconHTML returns the reference SVG for a named icon, or nothing for an unknown name.
func iconHTML(name string) string {
	ic, ok := iconPaths[name]
	if !ok {
		return ""
	}
	return "<svg class='" + ic.class + "' viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='1.8' stroke-linecap='round' stroke-linejoin='round' aria-hidden='true'>" + ic.paths + "</svg>"
}

func badgeClass(t Tone) string {
	if t == Neutral {
		return "badge"
	}
	return "badge badge--" + string(t)
}

func buttonClass(v ButtonVariant) string {
	if v == "" {
		v = ButtonPrimary
	}
	return "button button-" + string(v)
}

func buttonType(submit bool) string {
	if submit {
		return "submit"
	}
	return "button"
}

// describedBy lists the ids a field's messages are announced by, as the reference links them.
// rowsOf returns the textarea height, six rows unless the caller asks for another number.
func rowsOf(n int) int {
	if n <= 0 {
		return 6
	}
	return n
}

func describedBy(id string, help string, errors []string) string {
	var ids []string
	if len(errors) > 0 {
		ids = append(ids, id+"-error")
	}
	if help != "" {
		ids = append(ids, id+"-help")
	}
	return strings.Join(ids, " ")
}

func navLinkClass(active bool) string {
	if active {
		return "nav-link active"
	}
	return "nav-link"
}

func hasClass(class, name string) bool {
	return slices.Contains(strings.Fields(class), name)
}

// themeScript applies the saved or default theme before the page paints, as the reference does. A
// theme the server set on the root (the catalogue's ?theme=) is kept, so a fixed page stays fixed.
const themeScript = `<script>(function(){var r=document.documentElement;if(r.dataset.theme)return;try{r.dataset.theme=localStorage.getItem(r.dataset.themeKey)||'royal'}catch(e){r.dataset.theme='royal'}})()</script>`

// recordsPane is the reference records navigation pane. Its scripts find it by data attributes.
func recordsPane() string {
	return "<section class='nav-layer nav-pane' data-nav-layer='records' hidden aria-label='Records'>" +
		"<header class='nav-pane__header'><button type='button' class='nav-pane__icon-btn' data-nav-back aria-label='Close records pane' title='Close records pane'>" + iconHTML("arrow_left") + "</button>" +
		"<div class='nav-pane__heading'><strong data-nav-layer-title></strong><span class='nav-pane__count' data-nav-layer-count></span></div>" +
		"<div class='nav-pane__actions'><a class='nav-pane__icon-btn' data-nav-new href='#' aria-label='New record' title='New record'>" + iconHTML("plus") + "</a>" +
		"<button type='button' class='nav-pane__icon-btn' data-nav-pane-collapse aria-label='Collapse records pane' title='Collapse records pane'>" + iconHTML("close") + "</button></div></header>" +
		"<div class='nav-pane__search'><input type='search' class='ui-input nav-pane__filter' data-nav-search placeholder='Filter records…' aria-label='Filter records' autocomplete='off'></div>" +
		"<div class='nav-pane__body' data-nav-records></div>" +
		"<footer class='nav-pane__footer'><a class='nav-pane__all-link' data-nav-all href='#'>Open full table →</a></footer>" +
		"<div class='pane-resizer' data-resize-target='nav-pane' role='separator' aria-orientation='vertical' aria-label='Resize records pane' title='Drag to resize · double-click to reset' tabindex='0'></div></section>"
}

// IconNames lists the icons the kit has, sorted, for the component catalogue.
func IconNames() []string {
	return slices.Sorted(maps.Keys(iconPaths))
}
