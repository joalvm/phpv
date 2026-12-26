package matrix

import (
	"context"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// ApplyMsg asks the screen to apply the changes that wait, as the one change
// that runs: Run applies them, and the screen gives the matrix what it returns.
type ApplyMsg struct {
	Run func(ctx context.Context) AppliedMsg
}

// AppliedMsg is what an apply returns: the versions whose php.ini it
// regenerated, or the error that stopped it. A failed rename returns both.
type AppliedMsg struct {
	Result phpini.ApplyResult
	Err    error

	// wrote is true when the apply had changes to write in the layers.
	wrote bool
}

// loadedMsg is what the read of the layers returns: both matrices, with
// every installed version in the columns, or the error that stopped it. keep
// says that the pending changes survive the read.
type loadedMsg struct {
	keep       bool
	err        error
	extensions phpini.ExtensionMatrix
	settings   phpini.SettingMatrix
}

// NoticeKind is how a notice reads: what came of an action, something that
// needs a look, or what went wrong.
type NoticeKind int

// The kinds of notice.
const (
	Done NoticeKind = iota
	Warning
	Problem
)

// NoticeMsg is what the matrix tells the screen after a key or a read: the
// result of an apply, or why a key was refused. The screen shows it until the
// next key. A notice of the kind Problem has the error behind it in Err, with
// the hint of the matrix, when the failure comes from a use case, and has Text
// when the matrix refused the key itself. A notice with both says in Text what
// was done before the error. Chain asks to show the chain of Err too, as the
// hint of an error that phpv did not expect sends the user to it. Backups are
// the files that keep the php.ini that an apply replaced, which the notice
// says after what was done.
type NoticeMsg struct {
	Kind    NoticeKind
	Text    console.Text
	Err     error
	Chain   bool
	Backups []string
}

// ChangedMsg is what the matrix tells the screen after an apply that wrote
// something: a layer or a php.ini. What the screen shows of the machine may be
// out of date from then on.
type ChangedMsg struct{}

// FailedMsg is what the matrix tells the screen when the layers could not be
// read and it has none to show. Err returns the same error until the next read.
type FailedMsg struct {
	Err error
}

// say returns the matrix with a notice for the screen, which the next Update
// sends.
func (m Model) say(kind NoticeKind, key string, args ...any) Model {
	m.notice = &NoticeMsg{Kind: kind, Text: console.Text{Key: key, Args: args}}

	return m
}
