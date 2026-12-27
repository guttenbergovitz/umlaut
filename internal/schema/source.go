package schema

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Definitions returns each entry of a file's top level section as it is written there, comments
// and order kept, so that the panel can show a type or a form the way its author configured it.
// A file that does not parse yields nothing; loading reports that.
func Definitions(data []byte, section string) map[string]string {
	var file map[string]yaml.Node
	if yaml.Unmarshal(data, &file) != nil {
		return nil
	}
	node := file[section]
	out := map[string]string{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		var b strings.Builder
		enc := yaml.NewEncoder(&b)
		enc.SetIndent(2)
		entry := &yaml.Node{Kind: yaml.MappingNode, Content: node.Content[i : i+2]}
		if enc.Encode(entry) == nil && enc.Close() == nil {
			out[node.Content[i].Value] = b.String()
		}
	}
	return out
}

// DisplayName is what people read: the declared name, else the key with a capital letter.
func DisplayName(name, key string) string {
	if name != "" {
		return name
	}
	first, size := utf8.DecodeRuneInString(key)
	return string(unicode.ToUpper(first)) + key[size:]
}
