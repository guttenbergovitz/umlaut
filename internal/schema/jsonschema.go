package schema

import (
	"maps"
	"slices"
)

// draft202012 is the JSON Schema dialect every generated document declares (ADR 0021).
const draft202012 = "https://json-schema.org/draft/2020-12/schema"

// JSONSchema returns the JSON Schema 2020-12 document of one collection: the shape of a record's
// data, as a client sends it. Fields named in hidden are left out, so a caller sees only the fields
// it may read. Objects are closed, so an unknown field is refused, as the API refuses it.
func JSONSchema(c Collection, hidden []string) map[string]any {
	fields := make(map[string]Field, len(c.Fields))
	for name, f := range c.Fields {
		if !slices.Contains(hidden, name) {
			fields[name] = f
		}
	}
	out := objectSchema(fields)
	out["$schema"] = draft202012
	return out
}

// objectSchema closes an object over its fields. A field marked required is listed as required.
func objectSchema(fields map[string]Field) map[string]any {
	props := make(map[string]any, len(fields))
	var required []string
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		f := fields[name]
		props[name] = fieldSchema(f)
		if f.Required {
			required = append(required, name)
		}
	}
	out := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

// fieldSchema maps one field to its JSON type. Repeatable fields and relations holding several
// records become arrays; blocks are always arrays of typed alternatives (ADR 0043).
func fieldSchema(f Field) map[string]any {
	switch f.Type {
	case Blocks:
		return blocksSchema(f)
	case Relation, Image, File:
		item := map[string]any{"type": "string", "description": "ID of a record of type " + f.Target()}
		if f.Multiple {
			return listSchema(item, 0, true)
		}
		return item
	}
	item := scalarSchema(f)
	if f.Min != nil {
		item["minimum"] = *f.Min
	}
	if f.Max != nil {
		item["maximum"] = *f.Max
	}
	if f.Default != nil {
		item["default"] = jsonValue(f.Default)
	}
	if f.Repeatable {
		return listSchema(item, f.MaxItems, false)
	}
	return item
}

// scalarSchema is the JSON type of one value of a field.
func scalarSchema(f Field) map[string]any {
	switch f.Type {
	case Text, Textarea, Slug:
		s := map[string]any{"type": "string"}
		if f.MaxLength > 0 {
			s["maxLength"] = f.MaxLength
		}
		return s
	case Number:
		return map[string]any{"type": "number"}
	case Integer:
		return map[string]any{"type": "integer"}
	case Email, URL:
		format := "email"
		if f.Type == URL {
			format = "uri"
		}
		s := map[string]any{"type": "string", "format": format}
		if f.MaxLength > 0 {
			s["maxLength"] = f.MaxLength
		}
		return s
	case Boolean:
		return map[string]any{"type": "boolean"}
	case Select:
		item := map[string]any{"type": "string", "enum": f.Options.Values()}
		if f.Multiple {
			return listSchema(item, f.MaxItems, true)
		}
		return item
	case Date:
		return map[string]any{"type": "string", "format": "date"}
	case Datetime:
		return map[string]any{"type": "string", "format": "date-time"}
	case Group:
		return objectSchema(f.Fields)
	case Menu:
		return menuSchema(f)
	case Video:
		text := map[string]any{"type": "string"}
		return map[string]any{"type": "object", "additionalProperties": false, "required": []string{"provider", "id"}, "properties": map[string]any{
			"provider": map[string]any{"enum": []string{"youtube", "vimeo"}}, "id": text, "hash": text, "title": text, "thumbnail": text,
		}}
	case RichText, Table:
		return map[string]any{"type": "object", "required": []string{"type"}, "properties": map[string]any{"type": map[string]any{"const": "doc"}}}
	}
	return map[string]any{}
}

func listSchema(item map[string]any, maxItems int, unique bool) map[string]any {
	out := map[string]any{"type": "array", "items": item}
	if maxItems > 0 {
		out["maxItems"] = maxItems
	}
	if unique {
		out["uniqueItems"] = true
	}
	return out
}

// blocksSchema is an array whose entries are one of the declared block types. Each entry names its
// block in a type property, so the alternatives are told apart by a constant (ADR 0043).
func blocksSchema(f Field) map[string]any {
	names := slices.Sorted(maps.Keys(f.Blocks))
	alternatives := make([]any, 0, len(names))
	for _, name := range names {
		alt := objectSchema(f.Blocks[name].Fields)
		props := alt["properties"].(map[string]any)
		props["type"] = map[string]any{"const": name}
		alt["required"] = append([]string{"type"}, requiredOf(alt)...)
		alternatives = append(alternatives, alt)
	}
	return listSchema(map[string]any{"oneOf": alternatives}, f.MaxItems, false)
}

func requiredOf(obj map[string]any) []string {
	req, _ := obj["required"].([]string)
	return req
}
