package download

import (
	"errors"
	"strconv"
)

// The timeouts that cut an attempt short. Both are worth a retry.
var (
	errNoHeaders = errors.New("no response headers before the header timeout")
	errSilent    = errors.New("the body stayed silent past the silence timeout")
)

// StatusError reports a response whose status is not 200 OK. A 5xx or a
// 429 was retried first; any other status was not.
type StatusError struct {
	URL  string
	Code int
}

// Error names the URL and its status.
func (e *StatusError) Error() string {
	return "get " + e.URL + ": status " + strconv.Itoa(e.Code)
}

// ChecksumError reports a download whose SHA-256 is not the expected one.
// It is never retried: the same server sends the same bytes again.
type ChecksumError struct {
	URL string

	// Expected is the sum the caller gave, as it gave it. Actual is the
	// sum of the bytes received, in lowercase hexadecimal.
	Expected string
	Actual   string
}

// Error names the URL and both sums.
func (e *ChecksumError) Error() string {
	return "sha256 of " + e.URL + " is " + e.Actual + ", want " + e.Expected
}

// ReplaceError reports a file that was downloaded whole, with the sum that
// was asked for, and could not take the place of Dest: another program
// holds Dest, or the system refuses the rename for another reason. Dest is
// as it was.
type ReplaceError struct {
	URL  string
	Dest string

	// Err is the error of the rename, after the tries that Windows gets
	// for a file that is busy.
	Err error
}

// Error names the URL and the cause.
func (e *ReplaceError) Error() string {
	return "save " + e.URL + ": " + e.Err.Error()
}

// Unwrap returns the error of the rename.
func (e *ReplaceError) Unwrap() error {
	return e.Err
}
