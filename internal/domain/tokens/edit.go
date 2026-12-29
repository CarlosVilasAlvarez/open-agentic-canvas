package tokens

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
)

const (
	codeMissing = "tokens.missing"
	codeExists  = "tokens.exists"
)

// Update returns a new set with changes keyed by dotted path: nil deletes, an object merges and
// anything else replaces.
func (s *Set) Update(changes map[string]any) (*Set, error) {
	root := s.root.Clone()
	ordered, _ := jsonfile.Ordered(changes).(*jsonfile.Object)
	for _, path := range ordered.Keys() {
		value, _ := ordered.Get(path)
		parts := strings.Split(path, ".")
		if value == nil {
			if parent, ok := find(root, parts[:len(parts)-1]); ok {
				parent.Delete(parts[len(parts)-1])
			}
			continue
		}
		parent, err := s.ensure(root, parts[:len(parts)-1])
		if err != nil {
			return nil, err
		}
		merge(parent, parts[len(parts)-1], value)
	}
	return build(s.path, root)
}

// find walks down existing objects.
func find(o *jsonfile.Object, parts []string) (*jsonfile.Object, bool) {
	for _, part := range parts {
		v, _ := o.Get(part)
		child, ok := v.(*jsonfile.Object)
		if !ok {
			return nil, false
		}
		o = child
	}
	return o, true
}

// ensure walks down, creating the missing groups.
func (s *Set) ensure(o *jsonfile.Object, parts []string) (*jsonfile.Object, error) {
	for i, part := range parts {
		v, exists := o.Get(part)
		child, ok := v.(*jsonfile.Object)
		if exists && !ok {
			return nil, badValue(s.path, parts[:i+1], "is a value, not a group")
		}
		if !exists {
			child = jsonfile.NewObject()
			o.Set(part, child)
		}
		o = child
	}
	return o, nil
}

func merge(parent *jsonfile.Object, key string, value any) {
	changes, isObject := value.(*jsonfile.Object)
	switch {
	case value == nil:
		parent.Delete(key)
	case !isObject:
		parent.Set(key, value)
	default:
		current, _ := parent.Get(key)
		target, ok := current.(*jsonfile.Object)
		if !ok {
			target = jsonfile.NewObject()
			parent.Set(key, target)
		}
		for _, k := range changes.Keys() {
			v, _ := changes.Get(k)
			merge(target, k, v)
		}
	}
}

// Rename moves a token or a group to another dotted path, with the references to it and the
// theme overrides of it.
func (s *Set) Rename(from, to string) (*Set, error) {
	if from == to || strings.HasPrefix(to, from+".") {
		return nil, badValue(s.path, []string{from}, "cannot be renamed to "+to)
	}
	root := s.root.Clone()
	if err := s.move(root, from, to); err != nil {
		return nil, err
	}
	for _, name := range s.Themes() {
		if tree, ok := find(root, []string{themesKey, name}); ok {
			if _, found := lookup(tree, from); found {
				if err := s.move(tree, from, to); err != nil {
					return nil, err
				}
			}
		}
	}
	retarget(root, from, to)
	return build(s.path, root)
}

func lookup(root *jsonfile.Object, path string) (any, bool) {
	parts := strings.Split(path, ".")
	parent, ok := find(root, parts[:len(parts)-1])
	if !ok {
		return nil, false
	}
	return parent.Get(parts[len(parts)-1])
}

func (s *Set) move(root *jsonfile.Object, from, to string) error {
	value, ok := lookup(root, from)
	if !ok {
		message := fmt.Sprintf("%s: there is no token or group %q", s.path, from)
		return fault.New(fault.NotFound, codeMissing, message, "Use a dotted path such as color.ink")
	}
	if _, taken := lookup(root, to); taken {
		message := fmt.Sprintf("%s: %q already exists", s.path, to)
		return fault.New(fault.Conflict, codeExists, message, "Choose another name or delete it first")
	}
	source, target := strings.Split(from, "."), strings.Split(to, ".")
	parent, _ := find(root, source[:len(source)-1])
	last, renamed := source[len(source)-1], target[len(target)-1]
	if slices.Equal(source[:len(source)-1], target[:len(target)-1]) {
		parent.Rename(last, renamed)
		return nil
	}
	destination, err := s.ensure(root, target[:len(target)-1])
	if err != nil {
		return err
	}
	parent.Delete(last)
	destination.Set(renamed, value)
	return nil
}

// retarget rewrites {from} and {from.x} in every value.
func retarget(o *jsonfile.Object, from, to string) {
	for _, key := range o.Keys() {
		switch v, _ := o.Get(key); v := v.(type) {
		case *jsonfile.Object:
			retarget(v, from, to)
		case json.Number:
		case string:
			o.Set(key, reference.ReplaceAllStringFunc(v, func(match string) string {
				rest, ok := strings.CutPrefix(match[1:len(match)-1], from)
				if !ok || (rest != "" && rest[0] != '.') {
					return match
				}
				return "{" + to + rest + "}"
			}))
		}
	}
}
