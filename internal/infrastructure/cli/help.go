package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
)

const commandsHelp = `commands
  init                      create design/ here
  open                      print the viewer address
  serve [--port N] [--idle 30m]  run the server in the foreground
  stop                      stop the server
  doctor                    check the browser and the server, and say how to fix them
  mcp                       speak MCP on standard input and output
  version
  help [operation]

The other commands start the server when it is not running.
Every operation: --field value, --field=value, repeat a flag for a list, JSON for objects,
- reads standard input, @file reads a file. --json prints JSON. --project <folder>.
`

// overview lists what can be done.
func overview(registry *operations.Registry) string {
	var b strings.Builder
	b.WriteString("oac <operation> [arguments]\n\nStart with `oac init` in your project, then `oac open`. If something fails, `oac doctor`.\n\noperations\n")
	for _, o := range registry.All() {
		fmt.Fprintf(&b, "  %-24s  %s\n", usage(o), o.Summary)
	}
	b.WriteString("\n" + commandsHelp)
	return b.String()
}

func usage(o operations.Operation) string {
	words := []string{o.Name}
	required, _ := o.Schema()["required"].([]string)
	for _, name := range o.Positional {
		if slices.Contains(required, name) {
			words = append(words, "<"+name+">")
		} else {
			words = append(words, "["+name+"]")
		}
	}
	return strings.Join(words, " ")
}

// detail explains one operation.
func detail(o operations.Operation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "oac %s [--field value]\n%s.\n", usage(o), strings.TrimSuffix(o.Summary, "."))
	if o.Details != "" {
		b.WriteString(o.Details + "\n")
	}
	schema := o.Schema()
	required, _ := schema["required"].([]string)
	properties := propertiesOf(o)
	if len(properties) > 0 {
		b.WriteString("\nfields\n")
	}
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		b.WriteString("  " + fieldLine(name, properties[name], slices.Contains(required, name)) + "\n")
	}
	if o.Example != "" {
		fmt.Fprintf(&b, "\nexample input\n  %s\n", o.Example)
	}
	return b.String()
}

func fieldLine(name string, p property, required bool) string {
	kind := p.kind
	if kind == "" {
		kind = "any"
	}
	words := []string{"--" + name, kind}
	if required {
		words = append(words, "required")
	}
	line := strings.Join(words, " ")
	if description, ok := p.schema["description"].(string); ok {
		line += ": " + description
	}
	if enum, ok := p.schema["enum"].([]string); ok {
		line += " (" + strings.Join(enum, ", ") + ")"
	}
	return line
}
