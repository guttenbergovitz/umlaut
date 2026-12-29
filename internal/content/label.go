package content

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// RecordLabel returns the text that shows a record. The collection's label is used when it
// gives a non-blank result: a field name, or a pattern with {field} placeholders. Otherwise
// the first non-blank title, then name, then the record ID.
func RecordLabel(coll schema.Collection, rec Record) string {
	if coll.Label != "" {
		var out string
		if strings.Contains(coll.Label, "{") {
			out = coll.Label
			for name := range coll.Fields {
				out = strings.ReplaceAll(out, "{"+name+"}", labelValue(rec.Data[name]))
			}
		} else {
			out = labelValue(rec.Data[coll.Label])
		}
		if out = strings.TrimSpace(out); out != "" {
			return out
		}
	}
	for _, key := range []string{"title", "name"} {
		if v := strings.TrimSpace(labelValue(rec.Data[key])); v != "" {
			return v
		}
	}
	if coll.Singleton {
		return schema.DisplayName(coll.Name, rec.Type)
	}
	return rec.ID
}

// labelValue renders one stored value as text for a label.
func labelValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}
