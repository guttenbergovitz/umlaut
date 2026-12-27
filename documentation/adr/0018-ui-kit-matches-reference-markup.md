# 0018 UI kit matches the reference markup and assets

- Status: Accepted
- Date: 2026-12-21

## Context

The admin panel must look and behave like the reference panel. The kit in `internal/ui` first
used its own minimal stylesheet and class names, so the two panels diverged on layout, theme
handling, icons and the quick-search dialog.

The reference design system is the source of truth for markup, class names, theme names and
storage keys, and for the stylesheets, scripts and icons. The kit must not be a second design
system.

## Decision

1. The kit vendors the reference `admin.css`, `components.css`, `admin.js`, `components.js`,
   `favicon.svg` and the Lucide licence into `internal/ui/assets`. The `ui:assets` task copies
   them from a checkout of the reference, so the copies can be refreshed without hand edits.
2. The product name is replaced in the copies by the `ui:assets` task. The replacement word comes
   from `UMLAUT_UI_FROM`, so the repository itself holds no product name.
3. Templates emit the reference markup: class names, modifiers, `aria` attributes, element order and
   tooltips. Icons and the command palette are generated from the reference source, so they cannot
   drift by hand (`icons_gen.go`, `palette_gen.go`).
4. The theme names (`royal`, `dark`, `light`) and the theme control markup are the reference's. The
   document carries `data-theme-key="umlaut-theme"`; the storage key is the only intended
   difference in naming.
5. The sign-in page uses the reference layout without the navigation: theme control, brand card,
   error above the form, then the fields. The login field is named `login` (the API reads it), not
   `username`.

## Consequences

- The kit is one source of truth for the admin panel's appearance; reviewing a screen means
  comparing it with the reference, not with another stylesheet.
- Refreshing the reference needs `UMLAUT_UI_REFERENCE` and `UMLAUT_UI_FROM`. Without them the task
  stops with a message.
- Markup tests check the reference class names and attributes. They do not replace a visual check
  in both themes, which is still open.
- Generated files (`*_templ.go`, `icons_gen.go`, `palette_gen.go`) are committed; regenerate with
  `task ui:generate` after template edits.

## Not decided here

- An automated drift test between the copies and the reference. It needs the reference path at
  test time and is tracked as a follow-up.
- Side-by-side visual comparison in both themes.

## Amendment (2026-12-27): own mark

The brand mark and the favicon are umlaut's own, drawn from `documentation/brand/umlaut-signet.svg`. They
are no longer copied from the reference. Everything else in this decision stands.
