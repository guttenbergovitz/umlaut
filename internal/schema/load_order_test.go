package schema_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// Two bad collections: the reported error must be the same on every load, not whichever map
// iteration happens to visit first.
func TestLoad_ReportsTheSameFirstErrorEveryTime(t *testing.T) {
	const model = `collections:
  zebra:
    fields:
      x: {type: select}
  apple:
    fields:
      y: {type: select}
`
	first := ""
	for range 50 {
		_, err := schema.Load([]byte(model))
		if err == nil {
			t.Fatal("bad model loaded")
		}
		if first == "" {
			first = err.Error()
		}
		if err.Error() != first {
			t.Fatalf("error changed between loads: %q then %q", first, err.Error())
		}
	}
}
