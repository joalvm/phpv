package console

import "errors"

// UserError is an error as the user reads it: a stable English code for
// scripts, the keys of a message and a hint with their arguments, and
// whether it is bad usage. It is an error too, so a command returns
// it through cobra and Report finds it in the chain.
type UserError struct {
	Code        string
	MessageKey  string
	MessageArgs []any
	HintKey     string
	HintArgs    []any

	// BadUsage makes Report exit with ExitUsage instead of ExitError.
	BadUsage bool

	// Cause is the error behind this one, shown by --verbose.
	Cause error
}

// Error returns the code and, when there is one, the cause, in English.
func (e *UserError) Error() string {
	if e.Cause == nil {
		return e.Code
	}

	return e.Code + ": " + e.Cause.Error()
}

// Unwrap returns the cause.
func (e *UserError) Unwrap() error {
	return e.Cause
}

// Text is an argument of a message or a hint that is a text itself, like
// the rule that a message names: Report replaces it with the text of Key
// in the user's language, formatted with Args, which may hold Text too.
// A table has no translator, so this is how a row builds a message whose
// part reads in the user's language.
type Text struct {
	Key  string
	Args []any
}

// NotedError is an error with one more thing that the user must know, like
// where the text that a command could not use is kept. The error reads as
// Err does, with Note after its hint.
type NotedError struct {
	Err  error
	Note Text
}

// Error returns the text of the error that the note is about.
func (e *NotedError) Error() string {
	return e.Err.Error()
}

// Unwrap returns the error that the note is about.
func (e *NotedError) Unwrap() error {
	return e.Err
}

// HintedError is an error with a hint of its own, for a place that cannot
// follow the hint of the command line, like a screen that has no command to
// run again. The error reads as Err does, with Hint in place of its hint.
type HintedError struct {
	Err  error
	Hint Text
}

// Error returns the text of the error that the hint is about.
func (e *HintedError) Error() string {
	return e.Err.Error()
}

// Unwrap returns the error that the hint is about.
func (e *HintedError) Unwrap() error {
	return e.Err
}

// Row turns the errors it matches into a user error, and reports whether
// it matched.
type Row func(err error) (*UserError, bool)

// Table maps the errors of a feature to user errors. The first row that
// matches wins.
type Table []Row

// Sentinel returns a row that matches target with errors.Is.
func Sentinel(target error, user UserError) Row {
	return func(err error) (*UserError, bool) {
		if !errors.Is(err, target) {
			return nil, false
		}

		matched := user

		return &matched, true
	}
}

// Typed returns a row that matches an error of type T with errors.As, and
// builds the user error from it, so the message can take its fields.
func Typed[T error](build func(T) UserError) Row {
	return func(err error) (*UserError, bool) {
		typed, ok := errors.AsType[T](err)
		if !ok {
			return nil, false
		}

		matched := build(typed)

		return &matched, true
	}
}
