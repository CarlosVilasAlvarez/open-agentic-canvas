package jsonfile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// ShapeError is well formed JSON that does not have the expected shape.
type ShapeError struct {
	// Path leads to the wrong value: string keys and int indexes.
	Path []any
	// Reason says what is wrong there.
	Reason string
}

// Where writes the path as pages[0].sections, empty for the whole document.
func (e *ShapeError) Where() string {
	var b strings.Builder
	for _, step := range e.Path {
		switch step := step.(type) {
		case int:
			fmt.Fprintf(&b, "[%d]", step)
		case string:
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(step)
		}
	}
	return b.String()
}

// Error implements error.
func (e *ShapeError) Error() string {
	if where := e.Where(); where != "" {
		return where + ": " + e.Reason
	}
	return e.Reason
}

// Strict decodes into target, a pointer to a struct, refusing unknown fields and wrong types.
// It returns a *SyntaxError or a *ShapeError. Numbers inside `any` values are json.Number.
func Strict(data []byte, target any) error {
	tree, err := Decode(data)
	if err != nil {
		return err
	}
	if tree == nil {
		return &ShapeError{Reason: "expected an object, got null"}
	}
	whole := slot{value: tree, shape: reflect.TypeOf(target).Elem()}
	if wrong := whole.check(); wrong != nil {
		return wrong
	}
	d := json.NewDecoder(bytes.NewReader(withoutMark(data)))
	d.UseNumber()
	if err := d.Decode(target); err != nil {
		return &ShapeError{Reason: err.Error()}
	}
	return nil
}

// slot is a decoded value and the Go type it is meant to fill.
type slot struct {
	value any
	shape reflect.Type
	path  []any
}

func (s slot) wrong(reason string) *ShapeError { return &ShapeError{Path: s.path, Reason: reason} }

func (s slot) child(step, value any, shape reflect.Type) slot {
	return slot{value: value, shape: shape, path: append(slices.Clip(s.path), step)}
}

// check compares the value with its type. Null fits anything.
func (s slot) check() *ShapeError {
	if s.value == nil {
		return nil
	}
	switch s.shape.Kind() {
	case reflect.Struct:
		return s.object()
	case reflect.Slice:
		return s.list()
	case reflect.Map:
		return expect[*Object](s, "an object")
	case reflect.String:
		return expect[string](s, "text")
	case reflect.Bool:
		return expect[bool](s, "true or false")
	case reflect.Int:
		return s.wholeNumber()
	}
	return nil
}

func expect[T any](s slot, what string) *ShapeError {
	if _, ok := s.value.(T); ok {
		return nil
	}
	return s.wrong("expected " + what)
}

func (s slot) wholeNumber() *ShapeError {
	n, ok := s.value.(json.Number)
	if _, err := strconv.Atoi(string(n)); !ok || err != nil {
		return s.wrong("expected a whole number")
	}
	return nil
}

func (s slot) list() *ShapeError {
	list, ok := s.value.([]any)
	if !ok {
		return s.wrong("expected a list")
	}
	for i, item := range list {
		if wrong := s.child(i, item, s.shape.Elem()).check(); wrong != nil {
			return wrong
		}
	}
	return nil
}

func (s slot) object() *ShapeError {
	o, ok := s.value.(*Object)
	if !ok {
		return s.wrong("expected an object")
	}
	names, types := fields(s.shape)
	for _, key := range o.keys {
		i := slices.Index(names, key)
		if i < 0 {
			return s.wrong(fmt.Sprintf("unknown field %q, the fields here are %s", key, strings.Join(names, ", ")))
		}
		if wrong := s.child(key, o.values[key], types[i]).check(); wrong != nil {
			return wrong
		}
	}
	return nil
}

func fields(t reflect.Type) (names []string, types []reflect.Type) {
	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if field.IsExported() && name != "" && name != "-" {
			names = append(names, name)
			types = append(types, field.Type)
		}
	}
	return names, types
}
