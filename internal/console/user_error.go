package console

import "errors"

// UserError is an error as the user reads it: a stable English code for
// scripts, a message and a hint from the catalogs with their arguments,
// and whether it is bad usage. It is an error too, so a command returns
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
