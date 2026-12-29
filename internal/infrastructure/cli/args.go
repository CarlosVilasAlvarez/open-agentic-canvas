package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
)

// usageError is a command line that cannot be understood.
type usageError struct{ message, fix string }

func (e *usageError) Error() string { return e.message }

func misused(fix, format string, args ...any) error {
	return &usageError{message: fmt.Sprintf(format, args...), fix: fix}
}

// property is what the command line needs to know of a field.
type property struct {
	kind   string
	schema map[string]any
}

func propertiesOf(o operations.Operation) map[string]property {
	all := map[string]property{}
	declared, _ := o.Schema()["properties"].(map[string]any)
	for name, raw := range declared {
		schema, _ := raw.(map[string]any)
		kind, _ := schema["type"].(string)
		all[name] = property{kind: kind, schema: schema}
	}
	return all
}

// builder turns the words after an operation into its input.
type builder struct {
	operation  operations.Operation
	properties map[string]property
	stdin      io.Reader
	dir        string
	fields     map[string]any
	positional int
}

// input reads the arguments of an operation: positionals, --field value and --field=value.
func input(o operations.Operation, args []string, stdin io.Reader, dir string) (json.RawMessage, error) {
	b := &builder{operation: o, properties: propertiesOf(o), stdin: stdin, dir: dir, fields: map[string]any{}}
	for len(args) > 0 {
		used, err := b.take(args)
		if err != nil {
			return nil, err
		}
		args = args[used:]
	}
	data, err := json.Marshal(b.fields)
	if err != nil {
		return nil, fmt.Errorf("encode the input: %w", err)
	}
	return data, nil
}

// take reads the next field and returns how many words it was.
func (b *builder) take(args []string) (int, error) {
	flag, isFlag := strings.CutPrefix(args[0], "--")
	if !isFlag {
		return 1, b.place(args[0])
	}
	name, value, joined := strings.Cut(flag, "=")
	switch {
	case joined:
		return 1, b.set(name, value)
	case b.properties[name].kind == "boolean":
		if len(args) > 1 && (args[1] == "true" || args[1] == "false") {
			return 2, b.set(name, args[1])
		}
		return 1, b.set(name, "true")
	case len(args) < 2:
		return 0, misused("Write --"+name+" <value>", "--%s has no value", name)
	}
	return 2, b.set(name, args[1])
}

// place gives a word without a flag to the next positional field; a list takes all the rest.
func (b *builder) place(word string) error {
	names := b.operation.Positional
	if b.positional >= len(names) {
		return misused("Run `oac help "+b.operation.Name+"`", "%s does not take the argument %q", b.operation.Name, word)
	}
	name := names[b.positional]
	if b.properties[name].kind != "array" {
		b.positional++
	}
	return b.set(name, word)
}

// set adds a value, reading it from standard input for - and from a file for @path.
func (b *builder) set(name, word string) error {
	text, err := b.expand(word)
	if err != nil {
		return err
	}
	property := b.properties[name]
	switch property.kind {
	case "array":
		list, _ := b.fields[name].([]any)
		b.fields[name] = append(list, elements(text)...)
		return nil
	case "":
		if _, known := b.properties[name]; known && json.Valid([]byte(text)) {
			return b.once(name, json.RawMessage(text))
		}
	}
	return b.once(name, text)
}

func (b *builder) once(name string, value any) error {
	if _, ok := b.fields[name]; ok {
		return misused("Send it once", "--%s is given twice", name)
	}
	b.fields[name] = value
	return nil
}

// elements reads a whole list written as JSON, or else one element of it.
func elements(text string) []any {
	var list []json.RawMessage
	if strings.HasPrefix(strings.TrimSpace(text), "[") && json.Unmarshal([]byte(text), &list) == nil {
		all := make([]any, len(list))
		for i, element := range list {
			all[i] = element
		}
		return all
	}
	return []any{text}
}

// expand gives the text of an argument: itself, standard input for -, or the file named after @. CSS
// starts with @ too: @import "x" has spaces and names no file, so it is taken as it is.
func (b *builder) expand(word string) (string, error) {
	if word == "-" {
		data, err := io.ReadAll(b.stdin)
		if err != nil {
			return "", fmt.Errorf("read standard input: %w", err)
		}
		return string(data), nil
	}
	path, isFile := strings.CutPrefix(word, "@")
	if !isFile || path == "" {
		return word, nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(b.dir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil && strings.ContainsAny(word, " \n") {
		return word, nil
	}
	if err != nil {
		return "", misused("Give a file that exists after @, or send the text on standard input with -", "cannot read %s", word)
	}
	return string(data), nil
}

// globals takes out the flags that every command accepts, wherever they are.
func globals(args []string) (rest []string, project string, asJSON bool, err error) {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			asJSON = true
		case args[i] == "--project":
			if i+1 >= len(args) {
				return nil, "", false, misused("Write --project <folder>", "--project has no value")
			}
			i++
			project = args[i]
		case strings.HasPrefix(args[i], "--project="):
			project = strings.TrimPrefix(args[i], "--project=")
		default:
			rest = append(rest, args[i])
		}
	}
	return slices.Clip(rest), project, asJSON, nil
}
