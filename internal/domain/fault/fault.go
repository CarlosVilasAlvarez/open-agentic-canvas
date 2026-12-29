// Package fault is the one error type an agent can cause. Every fault says what failed and, when
// there is one, what to send instead.
package fault

import "fmt"

type Kind string

const (
	Invalid     Kind = "invalid"
	NotFound    Kind = "not_found"
	Conflict    Kind = "conflict"
	Unavailable Kind = "unavailable"
)

type Error struct {
	Kind    Kind
	Code    string
	Message string
	// Fix is the next thing to do, empty when the message already says it.
	Fix string
}

// Codes are lowercase segments joined by dots and are never renamed.
func New(kind Kind, code, message, fix string) *Error {
	return &Error{Kind: kind, Code: code, Message: message, Fix: fix}
}

func Newf(kind Kind, code, format string, args ...any) *Error {
	return &Error{Kind: kind, Code: code, Message: fmt.Sprintf(format, args...)}
}

func (e *Error) WithFix(format string, args ...any) *Error {
	fixed := *e
	fixed.Fix = fmt.Sprintf(format, args...)
	return &fixed
}

func (e *Error) Error() string {
	if e.Fix == "" {
		return e.Message
	}
	return e.Message + ". " + e.Fix
}
