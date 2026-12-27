package schema

import "fmt"

// checkDefaults checks default, min and max: a default must be a value the field itself accepts.
func checkDefaults(cname, fname string, f Field) error {
	at := fmt.Sprintf("collection %s field %s", cname, fname)
	number := f.Type == Number || f.Type == Integer
	switch {
	case (f.Min != nil || f.Max != nil) && !number:
		return fmt.Errorf("%s: min and max apply only to number and integer", at)
	case f.Min != nil && f.Max != nil && *f.Min > *f.Max:
		return fmt.Errorf("%s: min is above max", at)
	case f.Default == nil:
		return nil
	}
	switch f.Type {
	case Text, Textarea, Number, Integer, Email, URL, Boolean, Date, Datetime, Select:
	default:
		return fmt.Errorf("%s: %s takes no default", at, f.Type)
	}
	if f.Repeatable {
		return fmt.Errorf("%s: a repeatable field takes no default", at)
	}
	if msg := checkValue(f, jsonValue(f.Default)); msg != "" {
		return fmt.Errorf("%s: default %s (quote dates)", at, msg)
	}
	return nil
}

// jsonValue turns a value read from YAML into what the same value is once it has been through JSON.
func jsonValue(v any) any {
	switch v := v.(type) {
	case int:
		return float64(v)
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = jsonValue(v[i])
		}
		return out
	}
	return v
}

// ApplyDefaults gives a new record's missing fields their declared default. A field that is present,
// even as null, is left as it is.
func (c Collection) ApplyDefaults(data map[string]any) {
	for name, f := range c.Fields {
		if _, has := data[name]; !has && f.Default != nil {
			data[name] = jsonValue(f.Default)
		}
	}
}
