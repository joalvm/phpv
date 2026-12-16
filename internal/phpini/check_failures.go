package phpini

import "errors"

// checkFailures are the errors of the versions whose new php.ini failed its
// startup check, in version order, as stage returns them: each holds a
// *CheckError, so errors.As finds the first of them, and a change that
// leaves out what cannot load asks for all of them.
type checkFailures []error

// Error says each failure on a line of its own.
func (f checkFailures) Error() string {
	return errors.Join(f...).Error()
}

// Unwrap returns the failures.
func (f checkFailures) Unwrap() []error {
	return f
}

// checks returns the *CheckError of each version that failed, in version
// order.
func (f checkFailures) checks() []*CheckError {
	checks := make([]*CheckError, 0, len(f))

	for _, err := range f {
		if check, ok := errors.AsType[*CheckError](err); ok {
			checks = append(checks, check)
		}
	}

	return checks
}
