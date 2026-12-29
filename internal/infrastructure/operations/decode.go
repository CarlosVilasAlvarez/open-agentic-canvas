package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/words"
)

const (
	codeSyntax   = "input.syntax"
	codeUnknown  = "input.unknown_field"
	codeType     = "input.type"
	codeRequired = "input.required"
	codeValue    = "input.value"
)

// decode reads the input of an operation. It refuses what it does not understand, and accepts the
// slips that have only one meaning: one value for a list, a number, boolean or JSON value as text.
func decode(raw json.RawMessage, into any) error {
	tree, err := parse(raw)
	if err != nil {
		return err
	}
	clean, err := coerce(slot{tree, field{typ: reflect.TypeOf(into).Elem()}, "input"})
	if err != nil {
		return err
	}
	data, err := json.Marshal(clean)
	if err != nil {
		return fmt.Errorf("encode the input: %w", err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fault.Newf(fault.Invalid, codeType, "the input cannot be read: %v", err)
	}
	return nil
}

func parse(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return map[string]any{}, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var tree any
	if err := decoder.Decode(&tree); err != nil {
		return nil, syntaxFault(err.Error())
	}
	if _, more := decoder.Token(); more != io.EOF {
		return nil, syntaxFault("there is text after the JSON value")
	}
	return tree, nil
}

func syntaxFault(reason string) error {
	return fault.New(fault.Invalid, codeSyntax, "the input is not valid JSON: "+reason, "Send one JSON object with the fields of the operation")
}

// slot is one value being read: what was given, what the field takes and where it is.
type slot struct {
	value any
	field
	path string
}

// reader reads one shape of value. It is an interface so that lists and objects can read what
// they hold without knowing its shape.
type reader interface {
	read(s slot) (any, error)
}

type (
	textReader   struct{}
	flagReader   struct{}
	numberReader struct{}
	listReader   struct{}
	mapReader    struct{}
	structReader struct{}
	anyReader    struct{}
)

var readers = map[shape]reader{
	stringShape: textReader{}, booleanShape: flagReader{}, integerShape: numberReader{}, numberShape: numberReader{},
}

func readerOf(s shape) reader {
	switch s {
	case arrayShape:
		return listReader{}
	case mapShape:
		return mapReader{}
	case structShape:
		return structReader{}
	}
	if r, ok := readers[s]; ok {
		return r
	}
	return anyReader{}
}

func (anyReader) read(s slot) (any, error) { return s.value, nil }

// coerce returns the value in the form the type reads, or says what is wrong at its path.
func coerce(s slot) (any, error) {
	if s.value == nil {
		if nullable(s.typ) {
			return nil, nil
		}
		return nil, s.wrong()
	}
	return readerOf(shapeOf(s.typ)).read(s)
}

func (s slot) wrong() error { return typeFault(s.path, s.typ, s.value) }

func nullable(t reflect.Type) bool {
	return t.Kind() == reflect.Pointer || t.Kind() == reflect.Interface || shapeOf(t) == anyShape
}

func (textReader) read(s slot) (any, error) {
	text, ok := s.value.(string)
	if !ok {
		return nil, s.wrong()
	}
	if len(s.enum) > 0 && !slices.Contains(s.enum, text) {
		message := fmt.Sprintf("%s cannot be %q", s.path, text)
		return nil, fault.New(fault.Invalid, codeValue, message, "Use one of: "+strings.Join(s.enum, ", "))
	}
	return text, nil
}

func (flagReader) read(s slot) (any, error) {
	switch v := s.value.(type) {
	case bool:
		return v, nil
	case string:
		if v == "true" || v == "false" {
			return v == "true", nil
		}
	}
	return nil, s.wrong()
}

func (numberReader) read(s slot) (any, error) {
	var text string
	switch v := s.value.(type) {
	case json.Number:
		text = v.String()
	case string:
		text = strings.TrimSpace(v)
	}
	kind := indirect(s.typ)
	if shapeOf(kind) == integerShape {
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n, nil
		}
		return nil, s.wrong()
	}
	if n, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
		return n, nil
	}
	return nil, s.wrong()
}

// unquoted reads a list or object that was sent as JSON text.
func unquoted(value any, open string) any {
	text, ok := value.(string)
	if !ok || !strings.HasPrefix(strings.TrimSpace(text), open) {
		return value
	}
	tree, err := parse(json.RawMessage(text))
	if err != nil {
		return value
	}
	return tree
}

func (listReader) read(s slot) (any, error) {
	list, ok := unquoted(s.value, "[").([]any)
	if !ok {
		list = []any{unquoted(s.value, "[")}
	}
	item := field{typ: indirect(s.typ).Elem(), enum: s.enum}
	clean := make([]any, len(list))
	for i, element := range list {
		var err error
		if clean[i], err = coerce(slot{element, item, fmt.Sprintf("%s[%d]", s.path, i)}); err != nil {
			return nil, err
		}
	}
	return clean, nil
}

func (mapReader) read(s slot) (any, error) {
	object, ok := unquoted(s.value, "{").(map[string]any)
	if !ok {
		return nil, s.wrong()
	}
	item := field{typ: indirect(s.typ).Elem()}
	clean := make(map[string]any, len(object))
	for _, key := range slices.Sorted(maps.Keys(object)) {
		var err error
		if clean[key], err = coerce(slot{object[key], item, s.path + "." + key}); err != nil {
			return nil, err
		}
	}
	return clean, nil
}

func (structReader) read(s slot) (any, error) {
	object, ok := unquoted(s.value, "{").(map[string]any)
	if !ok {
		return nil, s.wrong()
	}
	fields := fieldsOf(indirect(s.typ))
	if err := unknown(object, fields, s.path); err != nil {
		return nil, err
	}
	clean := make(map[string]any, len(object))
	for _, next := range fields {
		given := object[next.name]
		if given == nil {
			if next.required {
				return nil, missing(next, s.path)
			}
			continue
		}
		var err error
		if clean[next.name], err = coerce(slot{given, next, inside(s.path, next.name)}); err != nil {
			return nil, err
		}
	}
	return clean, nil
}

// inside names a field: bare at the top of the input, else after its parent.
func inside(path, name string) string {
	if path == "input" {
		return name
	}
	return path + "." + name
}

func missing(f field, path string) error {
	message := fmt.Sprintf("%s is required", inside(path, f.name))
	fix := fmt.Sprintf("Send %s (%s)", f.name, describe(f.typ))
	if f.doc != "" {
		fix += ": " + f.doc
	}
	return fault.New(fault.Invalid, codeRequired, message, fix)
}

// unknown refuses fields that the type does not have, pointing at the one that was probably meant.
func unknown(object map[string]any, fields []field, path string) error {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.name
	}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		if slices.Contains(names, key) {
			continue
		}
		message := fmt.Sprintf("there is no field %q in %s", key, path)
		if len(names) == 0 {
			return fault.New(fault.Invalid, codeUnknown, message, "Send no fields")
		}
		fix := "The fields are " + strings.Join(names, ", ")
		if near, ok := closest(key, names); ok {
			fix = fmt.Sprintf("Did you mean %q? %s", near, fix)
		}
		return fault.New(fault.Invalid, codeUnknown, message, fix)
	}
	return nil
}

// closest returns the name fewest edits away, when it is near enough to be a slip.
func closest(word string, names []string) (string, bool) {
	best, distance := "", len(word)
	for _, name := range names {
		if d := words.Distance(strings.ToLower(word), strings.ToLower(name)); d < distance {
			best, distance = name, d
		}
	}
	return best, best != "" && distance <= 2
}

// describe names a type the way an agent writes it.
func describe(t reflect.Type) string {
	switch s := shapeOf(t); s {
	case anyShape:
		return "any value"
	case arrayShape:
		return "a list of " + plural(indirect(t).Elem())
	case mapShape, structShape:
		return "an object"
	case integerShape:
		return "a whole number"
	case numberShape:
		return "a number"
	case booleanShape:
		return "true or false"
	default:
		return "text"
	}
}

func plural(t reflect.Type) string {
	plurals := map[shape]string{
		stringShape: "texts", integerShape: "whole numbers", numberShape: "numbers",
		booleanShape: "booleans", mapShape: "objects", structShape: "objects",
	}
	if name, ok := plurals[shapeOf(t)]; ok {
		return name
	}
	return "values"
}

func typeFault(path string, expected reflect.Type, got any) error {
	message := fmt.Sprintf("%s must be %s, not %s", path, describe(expected), kindOf(got))
	return fault.New(fault.Invalid, codeType, message, "Send "+path+" as "+describe(expected))
}

// kindOf names a JSON value.
func kindOf(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return fmt.Sprintf("the text %q", shorten(v))
	case bool:
		return strconv.FormatBool(v)
	case json.Number:
		return "the number " + v.String()
	case []any:
		return "a list"
	}
	return "an object"
}

func shorten(text string) string {
	const limit = 40
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "..."
}
