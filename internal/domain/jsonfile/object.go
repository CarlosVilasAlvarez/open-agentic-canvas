// Package jsonfile reads and writes the JSON design files: it keeps the order of keys, keeps
// numbers as written and says precisely where a file is wrong.
package jsonfile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Object is a JSON object that remembers the order of its keys.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object { return &Object{values: map[string]any{}} }

// Keys returns the keys in order.
func (o *Object) Keys() []string { return slices.Clone(o.keys) }

// Get returns the value of a key.
func (o *Object) Get(key string) (any, bool) {
	v, ok := o.values[key]
	return v, ok
}

// Set replaces a value in place, or appends the key.
func (o *Object) Set(key string, value any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// Delete removes a key.
func (o *Object) Delete(key string) {
	delete(o.values, key)
	o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
}

// Rename changes the name of a key without moving it.
func (o *Object) Rename(from, to string) {
	i := slices.Index(o.keys, from)
	if i < 0 {
		return
	}
	o.keys[i] = to
	o.values[to] = o.values[from]
	delete(o.values, from)
}

// Clone returns a deep copy.
func (o *Object) Clone() *Object {
	c := NewObject()
	for _, k := range o.keys {
		v := o.values[k]
		if child, ok := v.(*Object); ok {
			v = child.Clone()
		}
		c.Set(k, v)
	}
	return c
}

// MarshalJSON writes the keys in order.
func (o *Object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := Compact(k)
		if err != nil {
			return nil, err
		}
		value, err := Compact(o.values[k])
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "%s:%s", key, value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func encode(v any, indent string) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", indent)
	if err := e.Encode(v); err != nil {
		return nil, fmt.Errorf("encode JSON: %w", err)
	}
	return b.Bytes(), nil
}

// Compact writes a value on one line, without escaping HTML characters.
func Compact(v any) ([]byte, error) {
	b, err := encode(v, "")
	return bytes.TrimSuffix(b, []byte("\n")), err
}

// Encode writes a design file: two spaces of indent and a final newline. The value must be made
// of JSON types, which every parsed or validated document is.
func Encode(v any) []byte {
	b, err := encode(v, "  ")
	if err != nil {
		return []byte("null\n")
	}
	return b
}

// Ordered turns a decoded Go value into the ordered form: maps become objects with their keys
// sorted (numbers by value) and numbers become json.Number.
func Ordered(v any) any {
	switch v := v.(type) {
	case map[string]any:
		o := NewObject()
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, naturally)
		for _, k := range keys {
			o.Set(k, Ordered(v[k]))
		}
		return o
	case float64:
		return json.Number(strconv.FormatFloat(v, 'f', -1, 64))
	case int:
		return json.Number(strconv.Itoa(v))
	}
	return v
}

func naturally(a, b string) int {
	x, errX := strconv.Atoi(a)
	y, errY := strconv.Atoi(b)
	if errX == nil && errY == nil {
		return x - y
	}
	return strings.Compare(a, b)
}

const exactInteger = 1 << 53

// Plain turns a value into maps, slices and float64. An integer too large for a float64 to hold
// exactly stays a json.Number. The result shares no map or slice with the argument.
func Plain(v any) any {
	switch v := v.(type) {
	case *Object:
		return Plain(v.values)
	case map[string]any:
		m := make(map[string]any, len(v))
		for k, item := range v {
			m[k] = Plain(item)
		}
		return m
	case []any:
		list := make([]any, len(v))
		for i, item := range v {
			list[i] = Plain(item)
		}
		return list
	case json.Number:
		return plainNumber(v)
	}
	return v
}

func plainNumber(n json.Number) any {
	f, err := n.Float64()
	if err != nil {
		return n
	}
	if i, err := n.Int64(); err == nil && (i > exactInteger || i < -exactInteger) {
		return n
	}
	return f
}
