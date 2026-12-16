package download

import (
	"errors"
	"net/http"
	"strconv"
)

// The timeouts that cut an attempt short. Both are worth a retry.
var (
	errNoHeaders = errors.New("no response headers before the header timeout")
	errSilent    = errors.New("the body stayed silent past the silence timeout")
)

// ErrInsecureRedirect reports a redirect from an https URL to an http
// one. It is never retried, and phpv never follows it.
var ErrInsecureRedirect = errors.New("a redirect from https to http")

// ErrInterrupted reports a download that the user interrupted, as
// Options.Interruptible tells. It is never retried, and no other URL is
// tried after it.
var ErrInterrupted = errors.New("the user interrupted the download")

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

// NotFound reports whether the server answered 404 Not Found, the status
// of a file that is not there.
func (e *StatusError) NotFound() bool {
	return e.Code == http.StatusNotFound
}

// ChecksumError reports a download whose SHA-256 is not the expected one.
// It is never retried: the same server sends the same bytes again.
type ChecksumError struct {
	URL string

	// Expected is the sum the caller gave, as it gave it. Actual is the
	// sum of the bytes received, in lowercase hexadecimal.
	Expected string
	Actual   string

	// Size is how many bytes were received.
	Size int64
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

// SourceFailure is the error of one URL of FileFrom.
type SourceFailure struct {
	URL string
	Err error
}

// SourcesError reports a file that no URL of FileFrom gave whole and with
// its sum. Failures holds the error of each URL, in the order they were
// tried.
type SourcesError struct {
	Failures []SourceFailure
}

// Error names how many URLs failed, and the last one with its error.
func (e *SourcesError) Error() string {
	last := e.Failures[len(e.Failures)-1]

	return "download from " + strconv.Itoa(len(e.Failures)) + " sources, the last " + last.URL + ": " + last.Err.Error()
}

// Unwrap returns the error of every URL, so errors.As finds the
// *ChecksumError or the *StatusError of any of them.
func (e *SourcesError) Unwrap() []error {
	errs := make([]error, len(e.Failures))
	for i, failure := range e.Failures {
		errs[i] = failure.Err
	}

	return errs
}

// SizeError reports a file that is larger than the bound of the client,
// Options.MaxFileSize: its Content-Length says so, or its body passes the
// bound while it is read. It is never retried: the same server sends the
// same file again.
type SizeError struct {
	URL string

	// Bound is the largest size, in bytes, that a file may have.
	Bound int64
}

// Error names the URL and the bound.
func (e *SizeError) Error() string {
	return "the file at " + e.URL + " passes " + strconv.FormatInt(e.Bound, 10) + " bytes"
}
