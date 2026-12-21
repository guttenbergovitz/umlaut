package schema

import (
	"fmt"
	"maps"
	"slices"
)

// Change is one difference between two content models.
type Change struct {
	Message  string
	Breaking bool
}

// Diff lists how the model changed from old to new. Every difference is reported, and
// Breaking marks the ones that can make stored records invalid (ADR 0010). The order is
// fixed: collections and fields are sorted by name.
func Diff(old, new *Model) []Change {
	var out []Change
	for _, name := range slices.Sorted(maps.Keys(union(old.Collections, new.Collections))) {
		oc, inOld := old.Collections[name]
		nc, inNew := new.Collections[name]
		switch {
		case inOld && !inNew:
			out = append(out, Change{fmt.Sprintf("collection %s removed", name), true})
		case !inOld && inNew:
			out = append(out, Change{fmt.Sprintf("collection %s added", name), false})
		default:
			out = append(out, diffFields(name, oc, nc)...)
		}
	}
	return out
}

func diffFields(coll string, old, new Collection) []Change {
	var out []Change
	for _, name := range slices.Sorted(maps.Keys(union(old.Fields, new.Fields))) {
		of, inOld := old.Fields[name]
		nf, inNew := new.Fields[name]
		path := coll + "." + name
		switch {
		case inOld && !inNew:
			out = append(out, Change{fmt.Sprintf("field %s removed", path), true})
		case !inOld && inNew && nf.Required:
			out = append(out, Change{fmt.Sprintf("new required field %s", path), true})
		case !inOld && inNew:
			out = append(out, Change{fmt.Sprintf("field %s added", path), false})
		case of.Type != nf.Type:
			out = append(out, Change{fmt.Sprintf("field %s changed type %s -> %s", path, of.Type, nf.Type), true})
		default:
			out = append(out, diffSameField(path, of, nf)...)
		}
	}
	return out
}

// diffSameField compares a field that keeps its name and type.
func diffSameField(path string, old, new Field) []Change {
	var out []Change
	switch {
	case !old.Required && new.Required:
		out = append(out, Change{fmt.Sprintf("field %s became required", path), true})
	case old.Required && !new.Required:
		out = append(out, Change{fmt.Sprintf("field %s no longer required", path), false})
	}
	switch {
	case old.MaxLength == new.MaxLength:
	case old.MaxLength == 0:
		out = append(out, Change{fmt.Sprintf("field %s gained a length limit of %d", path, new.MaxLength), true})
	case new.MaxLength == 0:
		out = append(out, Change{fmt.Sprintf("field %s lost its length limit", path), false})
	case new.MaxLength < old.MaxLength:
		out = append(out, Change{fmt.Sprintf("field %s max_length %d -> %d", path, old.MaxLength, new.MaxLength), true})
	default:
		out = append(out, Change{fmt.Sprintf("field %s max_length %d -> %d", path, old.MaxLength, new.MaxLength), false})
	}
	for _, o := range old.Options {
		if !slices.Contains(new.Options, o) {
			out = append(out, Change{fmt.Sprintf("field %s removed option %q", path, o), true})
		}
	}
	for _, o := range new.Options {
		if !slices.Contains(old.Options, o) {
			out = append(out, Change{fmt.Sprintf("field %s added option %q", path, o), false})
		}
	}
	return out
}

// union returns the keys of both maps. Values come from neither: the caller looks them up.
func union[V any](a, b map[string]V) map[string]struct{} {
	out := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		out[k] = struct{}{}
	}
	for k := range b {
		out[k] = struct{}{}
	}
	return out
}
