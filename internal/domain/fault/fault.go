// Package fault is the one error type an agent can cause. Every fault says what failed and, when
// there is one, what to send instead.
package fault

import "fmt"

// Kind groups faults by how a caller should react.
type Kind string

// The kinds of fault.
const (
	// Invalid means the request or a design file is wrong: fix it and send it again.
	Invalid Kind = "invalid"
	// NotFound means the target does not exist.
	NotFound Kind = "not_found"
	// Conflict means the request is right but clashes with what exists.
	Conflict Kind = "conflict"
	// Unavailable means something the tool needs is missing, such as Chromium.
	Unavailable Kind = "unavailable"
)

// Error is a fault with a stable machine-readable code.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	// Fix is the next thing to do, empty when the message already says it.
	Fix string
}

// New builds a fault. Codes are lowercase segments joined by dots and are never renamed.
func New(kind Kind, code, message, fix string) *Error {
	return &Error{Kind: kind, Code: code, Message: message, Fix: fix}
}

// Newf builds a fault without a fix from a formatted message.
func Newf(kind Kind, code, format string, args ...any) *Error {
	return &Error{Kind: kind, Code: code, Message: fmt.Sprintf(format, args...)}
}

// WithFix returns a copy of the fault with a formatted fix.
func (e *Error) WithFix(format string, args ...any) *Error {
	fixed := *e
	fixed.Fix = fmt.Sprintf(format, args...)
	return &fixed
}

// Error implements error.
func (e *Error) Error() string {
	if e.Fix == "" {
		return e.Message
	}
	return e.Message + ". " + e.Fix
}
