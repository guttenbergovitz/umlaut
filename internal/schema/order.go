package schema

import (
	"maps"
	"slices"

	"gopkg.in/yaml.v3"
)

// FieldNames lists the fields as the model file writes them. Fields the file does not write,
// such as presets and those of a model built in code, follow by name.
func (c Collection) FieldNames() []string {
	names := make([]string, 0, len(c.Fields))
	for _, n := range c.Order {
		if _, ok := c.Fields[n]; ok {
			names = append(names, n)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(c.Fields)) {
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return names
}

// fieldOrder reads the order of each collection's fields, which decoding into a map loses. The
// model has already been decoded, so a document that does not fit here just has no order.
func fieldOrder(data []byte) map[string][]string {
	var doc struct {
		Collections map[string]struct {
			Fields yaml.Node `yaml:"fields"`
		} `yaml:"collections"`
	}
	order := map[string][]string{}
	if yaml.Unmarshal(data, &doc) != nil {
		return order
	}
	for name, c := range doc.Collections {
		for i := 0; i+1 < len(c.Fields.Content); i += 2 {
			order[name] = append(order[name], c.Fields.Content[i].Value)
		}
	}
	return order
}
