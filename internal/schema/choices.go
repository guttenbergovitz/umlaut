package schema

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// Choice is one option of a select: the value records store and the label the panel shows.
type Choice struct {
	Value string
	Label string
}

// Choices are the options of a select, in the order the model writes them.
type Choices []Choice

// UnmarshalYAML reads an option written as its value, or as {value, label}.
func (c *Choice) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		c.Value = node.Value
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: an option is a value or {value, label}", node.Line)
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		switch key, value := node.Content[i].Value, node.Content[i+1].Value; key {
		case "value":
			c.Value = value
		case "label":
			c.Label = value
		default:
			return fmt.Errorf("line %d: an option has value and label, not %q", node.Line, key)
		}
	}
	if c.Value == "" {
		return fmt.Errorf("line %d: an option needs a value", node.Line)
	}
	return nil
}

// Values are the stored values of the options.
func (c Choices) Values() []string {
	out := make([]string, len(c))
	for i, o := range c {
		out[i] = o.Value
	}
	return out
}

// Has reports whether value is one of the options.
func (c Choices) Has(value string) bool {
	for _, o := range c {
		if o.Value == value {
			return true
		}
	}
	return false
}

// Label is what the panel shows for a value: the option's label, or the value itself.
func (c Choices) Label(value string) string {
	for _, o := range c {
		if o.Value == value && o.Label != "" {
			return o.Label
		}
	}
	return value
}
