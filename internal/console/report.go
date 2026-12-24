package console

import (
	"errors"
	"strings"
)

// Exit codes of phpv.
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// CodeUnexpected is the code of an error that no table maps.
const CodeUnexpected = "unexpected"

// ErrIncomplete ends a command that printed its result and must still
// fail, like phpv update when a version keeps its old patch: the result
// already says what the command could not do. Report prints nothing for
// it and exits with ExitError.
var ErrIncomplete = errors.New("the command could not do all it was asked")

type errorDocument struct {
	Error Failure `json:"error"`
}

// Failure is an error said as data: the body of the document of an error,
// and what a result holds for a part that failed, like a version whose
// php.ini could not be replaced.
type Failure struct {
	// Code is stable and English: a script decides by it.
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

// translator gives the text of a key in the user's language, formatted
// with args. app hands a console the translator of i18n, and the tests of
// console hand it texts of their own.
type translator interface {
	Text(key string, args ...any) string
}

// Report prints err as the user reads it and returns the exit code: 0
// for nil, ExitUsage for bad usage, ExitError otherwise. A user error
// already in the chain wins; then the first row of table that matches;
// then the unexpected error. ErrIncomplete prints nothing. Report ends the
// run, so it erases a line of progress that still shows, whatever err is.
//
// The error is a block on stderr: its message after the ERROR badge, and
// its hint after an arrow. With --json it is the document of an error on
// stdout instead. --verbose adds the chain of the error in a faint line.
//
// A write that fails here has no stream left to report to, and the exit
// code already says the command failed, so Report does not return it.
func (c *Console) Report(err error, table Table) int {
	c.ClearProgress()

	if err == nil {
		return ExitOK
	}

	if errors.Is(err, ErrIncomplete) {
		return ExitError
	}

	user := userError(err, table)

	if c.opts.JSON {
		_ = c.writeJSON(errorDocument{Error: c.failure(user)})
	} else {
		_ = c.errorBlock(&c.stderr, user)
	}

	if c.opts.Verbose {
		_ = c.chain(&c.stderr, err)
	}

	if user.BadUsage {
		return ExitUsage
	}

	return ExitError
}

// errorMessage prints the message of user on s as a block of kind, with a
// period at its end.
func (c *Console) errorMessage(s *stream, kind badgeKind, user *UserError) error {
	message := c.render(user.MessageKey, user.MessageArgs)
	if !strings.HasSuffix(message, ".") {
		message += "."
	}

	return c.badge(s, kind, kind.wordKey(), marked(message, TonePlain))
}

// errorBlock prints the message of user as an ERROR block on s, and then its
// hint after an arrow.
func (c *Console) errorBlock(s *stream, user *UserError) error {
	if err := c.errorMessage(s, badgeError, user); err != nil {
		return err
	}

	if user.HintKey == "" {
		return nil
	}

	return c.next(s, marked(c.render(user.HintKey, user.HintArgs), TonePlain))
}

// Describe returns the message and the hint of err, as Report words them
// in the user's language, without printing them: for a screen that shows an
// error where it has no line of stderr to print it on. An error is found as
// Report finds it, in the chain first and then in table. The texts hold no
// mark of a command.
func (c *Console) Describe(err error, table Table) (message, hint string) {
	return c.describe(userError(err, table))
}

// Incomplete ends a command that could not do all it was asked and whose
// document says why: with --json it prints document and returns ErrIncomplete,
// so no error document follows it. Without it, it returns err, which Report
// prints.
func (c *Console) Incomplete(document any, err error) error {
	if !c.opts.JSON {
		return err
	}

	if printErr := c.Document(document); printErr != nil {
		return printErr
	}

	return ErrIncomplete
}

// Diagnose returns err as data, as Report words it in the user's language
// and finds it, without printing it: for a result that holds an error among
// its data, like a version that phpv update could not update. Describe
// returns its message and its hint alone.
func (c *Console) Diagnose(err error, table Table) Failure {
	return c.failure(userError(err, table))
}

// failure returns user as data, in the user's language.
func (c *Console) failure(user *UserError) Failure {
	message, hint := c.describe(user)

	return Failure{Code: user.Code, Message: message, Hint: hint}
}

// describe returns the message and the hint of user in the user's
// language.
func (c *Console) describe(user *UserError) (message, hint string) {
	return c.text(user.MessageKey, user.MessageArgs), c.text(user.HintKey, user.HintArgs)
}

// Explain prints on stderr the message of err as Report words it, without
// its hint and without an exit code: for a problem that the command goes
// on from, like one that a question follows. In JSON mode it writes
// nothing, since a question asks nothing there.
func (c *Console) Explain(err error, table Table) error {
	if c.opts.JSON {
		return nil
	}

	return c.errorMessage(&c.stderr, badgeError, userError(err, table))
}

// ProblemOf prints err as the report of a command that goes on after it: its
// message in an ERROR block on stdout, as Report words it, and its hint after
// an arrow, like each version that phpv update could not update. The error
// that ends a command is Report's.
func (c *Console) ProblemOf(err error, table Table) error {
	return c.errorBlock(&c.stdout, userError(err, table))
}

// WarningOf prints the message of err, as Report words it, in a WARNING block
// on stdout, without its hint: for a problem that leaves the command done, with
// a step of its own after it, like a Composer that phpv could not update.
func (c *Console) WarningOf(err error, table Table) error {
	return c.errorMessage(&c.stdout, badgeWarning, userError(err, table))
}

// Unexpected reports whether err is one that neither its chain nor a row of
// table words for the user.
func Unexpected(err error, table Table) bool {
	return userError(err, table).Code == CodeUnexpected
}

// userError returns err as the user reads it: the user error in its chain,
// the one of the first row of table that matches, or the unexpected one. A
// note goes after the hint of the error that it is about, and a hint of its
// own replaces it.
func userError(err error, table Table) *UserError {
	if hinted, ok := errors.AsType[*HintedError](err); ok {
		user := *userError(hinted.Err, table)
		user.HintKey, user.HintArgs = hinted.Hint.Key, hinted.Hint.Args

		return &user
	}

	if noted, ok := errors.AsType[*NotedError](err); ok {
		user := *userError(noted.Err, table)
		user.HintArgs = []any{Text{Key: user.HintKey, Args: user.HintArgs}, noted.Note}
		user.HintKey = "console.noted"

		return &user
	}

	if user, ok := errors.AsType[*UserError](err); ok {
		return user
	}

	for _, row := range table {
		if user, ok := row(err); ok {
			return user
		}
	}

	return &UserError{
		Code:       CodeUnexpected,
		MessageKey: "console.unexpected",
		HintKey:    "console.unexpected_hint",
	}
}
