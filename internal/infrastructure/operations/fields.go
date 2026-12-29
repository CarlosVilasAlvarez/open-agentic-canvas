package operations

import (
	"encoding"
	"encoding/json"
	"reflect"
	"strings"
)

// field is one input of a struct, as its tags describe it.
type field struct {
	name     string
	typ      reflect.Type
	doc      string
	required bool
	enum     []string
}

// fieldsOf lists the inputs of a struct the way encoding/json sees them, embedded structs included.
func fieldsOf(t reflect.Type) []field {
	var fields []field
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" && indirect(f.Type).Kind() == reflect.Struct {
			fields = append(fields, fieldsOf(indirect(f.Type))...)
			continue
		}
		if !f.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		next := field{name: name, typ: f.Type, doc: f.Tag.Get("doc"), required: f.Tag.Get("required") == "true"}
		if enum := f.Tag.Get("enum"); enum != "" {
			next.enum = strings.Split(enum, ",")
		}
		fields = append(fields, next)
	}
	return fields
}

func indirect(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// shape is what kind of JSON value a type takes.
type shape string

const (
	anyShape     shape = ""
	stringShape  shape = "string"
	booleanShape shape = "boolean"
	integerShape shape = "integer"
	numberShape  shape = "number"
	arrayShape   shape = "array"
	mapShape     shape = "map"
	structShape  shape = "object"
)

var shapes = map[reflect.Kind]shape{
	reflect.String: stringShape, reflect.Bool: booleanShape,
	reflect.Int: integerShape, reflect.Int8: integerShape, reflect.Int16: integerShape,
	reflect.Int32: integerShape, reflect.Int64: integerShape, reflect.Uint: integerShape,
	reflect.Uint8: integerShape, reflect.Uint16: integerShape, reflect.Uint32: integerShape,
	reflect.Uint64: integerShape, reflect.Float32: numberShape, reflect.Float64: numberShape,
	reflect.Slice: arrayShape, reflect.Array: arrayShape, reflect.Map: mapShape,
	reflect.Struct: structShape,
}

// shapeOf says how a type reads JSON. Types that decode themselves can take anything.
func shapeOf(t reflect.Type) shape {
	t = indirect(t)
	pointer := reflect.PointerTo(t)
	switch {
	case pointer.Implements(reflect.TypeFor[json.Unmarshaler]()):
		return anyShape
	case pointer.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()):
		return stringShape
	case t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8:
		return stringShape
	}
	return shapes[t.Kind()]
}
