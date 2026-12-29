package markup

import (
	"fmt"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const (
	codeUnclosed           = "markup.unclosed"
	codeUnexpectedClose    = "markup.unexpected_close"
	codeUnquotedAttribute  = "markup.unquoted_attribute"
	codeDuplicateAttribute = "markup.duplicate_attribute"
	codeUppercaseTag       = "markup.uppercase_tag"
	codeDocument           = "markup.document"
	codeSelfClosed         = "markup.self_closed"
	codeNesting            = "markup.nesting"
	codeSyntax             = "markup.syntax"
	codeOverlappingEdits   = "markup.overlapping_edits"
	codeEditRange          = "markup.edit_out_of_range"
)

func (d *Document) invalid(offset int, code, fix, format string, args ...any) error {
	line, column := d.Position(offset)
	message := fmt.Sprintf("%s:%d:%d: %s", d.Path, line, column, fmt.Sprintf(format, args...))
	return fault.New(fault.Invalid, code, message, fix)
}
