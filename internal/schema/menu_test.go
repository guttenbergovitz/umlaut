package schema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const menuModel = `
locales: {default: en, supported: [en, pl]}
collections:
  pages: {fields: {title: {type: text}}}
  articles: {fields: {title: {type: text}}}
  main_menu:
    singleton: true
    fields:
      items: {type: menu, to: %s, max_depth: %d}
`

func loadMenu(t *testing.T, to string, depth int) *Model {
	t.Helper()
	m, err := Load([]byte(fmt.Sprintf(menuModel, to, depth)))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func decodeMenu(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMenu_AcceptsATreeOfLinksAndHeadings(t *testing.T) {
	m := loadMenu(t, "[pages, articles]", 2)
	v := decodeMenu(t, `[
		{"label": {"en": "Offer", "pl": "Oferta"}, "record": {"type": "pages", "id": "p1"},
		 "children": [{"label": "Contact", "url": "/contact"}, {"record": {"type": "articles", "id": "a1"}, "children": []}]},
		{"label": "Company"}]`)
	menu := m.Collections["main_menu"]
	if errs := menu.Validate(map[string]any{"items": v}); len(errs) > 0 {
		t.Fatalf("refused: %v", errs)
	}
	var got []string
	for _, ref := range menu.Refs(map[string]any{"items": v}) {
		got = append(got, ref.Where()+ref.Def.Target()+"/"+ref.IDs[0])
	}
	if want := []string{"item 1 pages/p1", "item 1.2 articles/a1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("refs = %v, want %v", got, want)
	}
	if !menu.CanRefer("articles") || menu.CanRefer("main_menu") {
		t.Error("CanRefer does not follow the menu's types")
	}
}

func TestMenu_NamesTheRefusedItem(t *testing.T) {
	m := loadMenu(t, "pages", 2)
	many := strings.TrimSuffix(strings.Repeat(`{"label":"x"},`, MaxMenuItems+1), ",")
	for raw, want := range map[string]string{
		`"text"`:                          "expected a list",
		`[1]`:                             "item 1 must be an object",
		`[{}]`:                            "item 1 needs a label",
		`[{"label":" "}]`:                 "item 1 needs a label",
		`[{"label":{"pl":"Oferta"}}]`:     "item 1 needs a label in en",
		`[{"label":{"en":"a","de":"b"}}]`: "unknown language de",
		`[{"label":{"en":"a","pl":""}}]`:  "label in pl must be a text",
		`[{"label":"a","icon":"x"}]`:      "unknown key icon",
		`[{"label":"a","url":"javascript:alert(1)"}]`:                           "needs an address",
		`[{"label":"a","url":"//evil.example"}]`:                                "needs an address",
		`[{"label":"a","url":""}]`:                                              "needs an address",
		`[{"label":"a","url":"/x","record":{"type":"pages","id":"1"}}]`:         "keep one",
		`[{"label":"a","record":{"type":"articles","id":"1"}}]`:                 "cannot link to a record of type articles",
		`[{"label":"a","record":{"type":"pages","id":""}}]`:                     "needs a record",
		`[{"label":"a","children":{}}]`:                                         "children must be a list",
		`[{"label":"a","children":[{"label":"b","children":[{"label":"c"}]}]}]`: "item 1.1 cannot have items below it",
		`[` + many + `]`: "more than 200 items",
	} {
		errs := m.Collections["main_menu"].Validate(map[string]any{"items": decodeMenu(t, raw)})
		if len(errs) != 1 || !strings.Contains(errs[0].Message, want) {
			t.Errorf("%.80s: errors = %v, want one with %q", raw, errs, want)
		}
	}
}

func TestMenu_RefusesABadDefinition(t *testing.T) {
	for def, want := range map[string]string{
		"{type: menu, max_depth: 6}":                             "max_depth is 1 to 5",
		"{type: menu, to: [ghosts]}":                             "not a collection",
		"{type: menu, to: [pages, pages]}":                       "listed twice",
		"{type: menu, localized: true}":                          "cannot be localized",
		"{type: menu, repeatable: true}":                         "cannot be repeatable",
		"{type: text, max_depth: 2}":                             "applies only to menu",
		"{type: relation, to: [pages, m]}":                       "has one target",
		"{type: group, fields: {x: {type: menu}}}":               "not allowed inside a group",
		"{type: group, fields: {x: {type: text, max_depth: 2}}}": "max_depth",
	} {
		_, err := Load([]byte("locales: {default: en, supported: [en]}\ncollections:\n  pages: {fields: {t: {type: text}}}\n  m: {localisation: {mode: fields}, fields: {f: " + def + "}}\n"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v, want %q", def, err, want)
		}
	}
}

func TestMenu_DiffMarksOnlyNarrowingAsBreaking(t *testing.T) {
	wide := loadMenu(t, "[pages, articles]", 3)
	narrow := loadMenu(t, "[pages]", 2)
	for _, c := range Diff(wide, narrow) {
		if !c.Breaking {
			t.Errorf("not breaking: %s", c.Message)
		}
	}
	if n := len(Diff(wide, narrow)); n != 2 {
		t.Errorf("changes = %d, want 2", n)
	}
	for _, c := range Diff(narrow, wide) {
		if c.Breaking {
			t.Errorf("breaking: %s", c.Message)
		}
	}
}
