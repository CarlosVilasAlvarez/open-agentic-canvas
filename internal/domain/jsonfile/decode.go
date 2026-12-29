package jsonfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// SyntaxError is JSON that cannot be read.
type SyntaxError struct {
	Line, Column int
	Reason       string
}

// Error implements error.
func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Reason)
}

// Decode reads one JSON value: objects as *Object and numbers as json.Number.
func Decode(data []byte) (any, error) {
	data = withoutMark(data)
	var whole json.RawMessage
	if err := json.Unmarshal(data, &whole); err != nil {
		return nil, syntaxError(data, err)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	return value(d)
}

func syntaxError(data []byte, err error) error {
	offset := len(data)
	var at *json.SyntaxError
	if errors.As(err, &at) {
		offset = min(int(at.Offset), len(data))
	}
	before := data[:offset]
	start := bytes.LastIndexByte(before, '\n') + 1
	return &SyntaxError{
		Line:   bytes.Count(before, []byte("\n")) + 1,
		Column: max(utf8.RuneCount(before[start:]), 1),
		Reason: err.Error(),
	}
}

func value(d *json.Decoder) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, fmt.Errorf("read JSON: %w", err)
	}
	switch token {
	case json.Delim('{'):
		return object(d)
	case json.Delim('['):
		return array(d)
	}
	return token, nil
}

func object(d *json.Decoder) (any, error) {
	o := NewObject()
	for d.More() {
		key, err := value(d)
		if err != nil {
			return nil, err
		}
		item, err := value(d)
		if err != nil {
			return nil, err
		}
		name, _ := key.(string)
		o.Set(name, item)
	}
	_, err := value(d)
	return o, err
}

func array(d *json.Decoder) (any, error) {
	list := []any{}
	for d.More() {
		item, err := value(d)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	_, err := value(d)
	return list, err
}

// withoutMark drops the byte order mark that some Windows editors put first.
func withoutMark(data []byte) []byte { return bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) }
