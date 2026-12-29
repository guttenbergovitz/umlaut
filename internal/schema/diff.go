package schema

import (
	"fmt"
	"maps"
	"reflect"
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
			out = append(out, singletonChange(name, oc, nc)...)
			out = append(out, diffFields(name, oc, nc)...)
		}
	}
	return out
}

// singletonChange reports a collection that starts or stops holding at most one record. A new
// singleton can already hold more than one record, so it is breaking.
func singletonChange(name string, old, new Collection) []Change {
	switch {
	case !old.Singleton && new.Singleton:
		return []Change{{fmt.Sprintf("collection %s became a singleton", name), true}}
	case old.Singleton && !new.Singleton:
		return []Change{{fmt.Sprintf("collection %s is no longer a singleton", name), false}}
	}
	return nil
}

func diffFields(coll string, old, new Collection) []Change {
	return diffFieldMap(coll, old.Fields, new.Fields)
}

// diffFieldMap compares the fields of a collection, a group or a block. path names the owner.
func diffFieldMap(owner string, oldFields, newFields map[string]Field) []Change {
	var out []Change
	for _, name := range slices.Sorted(maps.Keys(union(oldFields, newFields))) {
		of, inOld := oldFields[name]
		nf, inNew := newFields[name]
		path := owner + "." + name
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
	out = append(out, relationChanges(path, old, new)...)
	out = append(out, listChanges(path, old, new)...)
	out = append(out, diffFieldMap(path, old.Fields, new.Fields)...)
	out = append(out, blockChanges(path, old.Blocks, new.Blocks)...)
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
	for _, o := range old.Options.Values() {
		if !new.Options.Has(o) {
			out = append(out, Change{fmt.Sprintf("field %s removed option %q", path, o), true})
		}
	}
	for _, o := range new.Options.Values() {
		if !old.Options.Has(o) {
			out = append(out, Change{fmt.Sprintf("field %s added option %q", path, o), false})
		}
	}
	return out
}

// relationChanges compares what a relation points at and which records it may hold. A change
// of target or filter can make a stored reference invalid, and a single value becoming a list
// (or the reverse) changes the stored shape.
func relationChanges(path string, old, new Field) []Change {
	var out []Change
	if old.Type == Menu {
		return menuChanges(path, old, new)
	}
	if old.Target() != new.Target() {
		out = append(out, Change{fmt.Sprintf("field %s changed its target %s -> %s", path, old.Target(), new.Target()), true})
	}
	if old.Multiple != new.Multiple {
		out = append(out, Change{fmt.Sprintf("field %s changed multiple %t -> %t", path, old.Multiple, new.Multiple), true})
	}
	if !reflect.DeepEqual(old.Filter, new.Filter) {
		out = append(out, Change{fmt.Sprintf("field %s changed its filter", path), true})
	}
	return out
}

// listChanges compares a repeatable field and its item cap. Only a tighter cap is breaking: a
// cap that is added or lowered can refuse stored lists, and a cap that is lifted refuses nothing.
func listChanges(path string, old, new Field) []Change {
	var out []Change
	if old.Repeatable != new.Repeatable {
		out = append(out, Change{fmt.Sprintf("field %s changed repeatable %t -> %t", path, old.Repeatable, new.Repeatable), true})
	}
	switch {
	case old.MaxItems == new.MaxItems:
	case old.MaxItems == 0:
		out = append(out, Change{fmt.Sprintf("field %s gained a cap of %d items", path, new.MaxItems), true})
	case new.MaxItems == 0:
		out = append(out, Change{fmt.Sprintf("field %s lost its cap of %d items", path, old.MaxItems), false})
	case new.MaxItems < old.MaxItems:
		out = append(out, Change{fmt.Sprintf("field %s max_items %d -> %d", path, old.MaxItems, new.MaxItems), true})
	default:
		out = append(out, Change{fmt.Sprintf("field %s max_items %d -> %d", path, old.MaxItems, new.MaxItems), false})
	}
	return out
}

// blockChanges compares the block types of a blocks field. A removed type makes its stored
// blocks invalid; an added type makes no stored block invalid. Each type's fields are compared
// like a group's.
func blockChanges(path string, old, new map[string]Field) []Change {
	var out []Change
	for _, name := range slices.Sorted(maps.Keys(union(old, new))) {
		ob, inOld := old[name]
		nb, inNew := new[name]
		block := path + "." + name
		switch {
		case inOld && !inNew:
			out = append(out, Change{fmt.Sprintf("field %s removed block %s", path, name), true})
		case !inOld && inNew:
			out = append(out, Change{fmt.Sprintf("field %s added block %s", path, name), false})
		default:
			out = append(out, diffFieldMap(block, ob.Fields, nb.Fields)...)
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
