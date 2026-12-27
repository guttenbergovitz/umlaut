package schema

import (
	"maps"
	"slices"

	"gopkg.in/yaml.v3"
)

// FieldNames lists the fields as the model file writes them. Fields the file does not write,
// such as presets and those of a model built in code, follow by name.
func (c Collection) FieldNames() []string { return inOrder(c.Order, c.Fields) }

// FieldNames lists the fields of a group or of one block in the written order.
func (f Field) FieldNames() []string { return inOrder(f.Order, f.Fields) }

// BlockNames lists the block types of a blocks field in the written order.
func (f Field) BlockNames() []string { return inOrder(f.Order, f.Blocks) }

func inOrder(order []string, fields map[string]Field) []string {
	names := make([]string, 0, len(fields))
	for _, n := range order {
		if _, ok := fields[n]; ok {
			names = append(names, n)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return names
}

// fieldNodes reads the written fields of each collection, whose order decoding into a map loses.
// The model has already been decoded, so a document that does not fit here just has no order.
func fieldNodes(data []byte) map[string]yaml.Node {
	var doc struct {
		Collections map[string]struct {
			Fields yaml.Node `yaml:"fields"`
		} `yaml:"collections"`
	}
	out := map[string]yaml.Node{}
	if yaml.Unmarshal(data, &doc) != nil {
		return out
	}
	for name, c := range doc.Collections {
		out[name] = c.Fields
	}
	return out
}

// written returns the keys of a mapping in order, with the value of each.
func written(node *yaml.Node) ([]string, map[string]*yaml.Node) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	var names []string
	values := map[string]*yaml.Node{}
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			names = append(names, node.Content[i].Value)
			values[node.Content[i].Value] = node.Content[i+1]
		}
	}
	return names, values
}

// keepOrder records the written order of fields, and of what groups and blocks hold inside them.
// It returns the names at this level.
func keepOrder(fields map[string]Field, node *yaml.Node) []string {
	names, values := written(node)
	for name, value := range values {
		f, ok := fields[name]
		if !ok {
			continue
		}
		_, inside := written(value)
		if n := inside["fields"]; n != nil {
			f.Order = keepOrder(f.Fields, n)
		}
		if n := inside["blocks"]; n != nil {
			f.Order = keepOrder(f.Blocks, n)
		}
		fields[name] = f
	}
	return names
}
