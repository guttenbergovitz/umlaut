package admin

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// outline writes the list as "level label", so a test reads like the tree.
func outline(items []menuItem) string {
	var out []string
	for _, item := range items {
		out = append(out, strings.Repeat("-", item.Level)+item.Labels[""])
	}
	return strings.Join(out, " ")
}

func outlined(text string) []menuItem {
	var out []menuItem
	for _, word := range strings.Fields(text) {
		label := strings.TrimLeft(word, "-")
		out = append(out, menuItem{Level: len(word) - len(label), Labels: map[string]string{"": label}})
	}
	return out
}

func TestMenuOperation_MovesAnItemWithWhatIsBelowIt(t *testing.T) {
	f := schema.Field{Type: schema.Menu}
	const start = "a -b --c -d e -f"
	for _, c := range []struct {
		op    string
		i     int
		want  string // empty when the button must be off
		shown int
	}{
		{"up", 0, "", 0}, {"up", 1, "", 0}, {"up", 3, "a -d -b --c e -f", 1}, {"up", 4, "e -f a -b --c -d", 0},
		{"down", 0, "e -f a -b --c -d", 2}, {"down", 1, "a -d -b --c e -f", 2}, {"down", 3, "", 0}, {"down", 4, "", 0},
		{"in", 0, "", 0}, {"in", 1, "", 0}, {"in", 3, "a -b --c --d e -f", 3}, {"in", 4, "a -b --c -d -e --f", 4},
		{"out", 0, "", 0}, {"out", 1, "a -d b -c e -f", 2}, {"out", 2, "a -b -c -d e -f", 2}, {"out", 5, "a -b --c -d e f", 5},
		{"remove", 1, "a -d e -f", -1}, {"after", 1, "a -b --c - -d e -f", 3}, {"add", -1, "a -b --c -d e -f ", 6},
		{"up", 9, "", 0}, {"sideways", 1, "", 0},
	} {
		items := outlined(start)
		got, shown, err := applyMenuOperation(f, items, c.op, c.i)
		if c.want == "" {
			if err == nil {
				t.Errorf("%s %d: allowed: %s", c.op, c.i, outline(got))
			}
			continue
		}
		if err != nil || outline(got) != c.want || shown != c.shown {
			t.Errorf("%s %d = %q shown %d (%v), want %q shown %d", c.op, c.i, outline(got), shown, err, c.want, c.shown)
		}
		if outline(items) != start {
			t.Fatalf("%s changed its input", c.op)
		}
	}
	// c is on the last level, so b with c below it cannot go deeper.
	if _, _, err := applyMenuOperation(f, outlined("a -b -c --d"), "in", 2); err == nil {
		t.Error("an item went below the deepest level")
	}
}

func TestMenu_FormKeepsTheTree(t *testing.T) {
	f := schema.Field{Type: schema.Menu, To: schema.Names{"pages"}, Locales: schema.Locales{Default: "en", Supported: []string{"pl", "en"}}}
	want := []any{
		map[string]any{"label": map[string]any{"en": "Offer", "pl": "Oferta"}, "record": map[string]any{"type": "pages", "id": "p1"}, "children": []any{
			map[string]any{"label": "Contact", "url": "/contact"},
		}},
		map[string]any{"label": "Company"},
		// Unfinished choices stay on a refused form.
		map[string]any{"record": map[string]any{"type": "pages", "id": ""}},
		map[string]any{"url": ""},
	}
	got := menuTree(f, parseMenu(url.Values{
		"m.0.level": {"0"}, "m.0.label.en": {"Offer"}, "m.0.label.pl": {"Oferta"}, "m.0.link": {"type:pages"}, "m.0.record.pages": {"p1"}, "m.0.url": {"/left-over"},
		"m.1.level": {"1"}, "m.1.label.en": {" Contact "}, "m.1.link": {"url"}, "m.1.url": {"/contact"},
		"m.2.level": {"0"}, "m.2.label.en": {"Company"}, "m.2.link": {""},
		"m.3.level": {"0"}, "m.3.link": {"type:pages"},
		"m.4.level": {"0"}, "m.4.link": {"url"},
	}, "m", f))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tree = %v\nwant   %v", got, want)
	}
	if again := menuTree(f, menuItems(f, got)); !reflect.DeepEqual(again, want) {
		t.Errorf("stored and shown again = %v", again)
	}
}
