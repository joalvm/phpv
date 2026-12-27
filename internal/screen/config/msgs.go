package config

import (
	"context"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpmanual"
)

// LoadedMsg is what the read of the layers returns: what every installed
// version has and the manual, or the error that stopped it. Update takes it.
type LoadedMsg struct {
	Err        error
	Extensions phpini.LoadedExtensions
	Settings   phpini.SettingList
	Manual     *phpmanual.Manual

	// Behind are the installed versions whose php.ini does not have the
	// layers yet.
	Behind []string

	// saved is true for the read that follows a save, whose changes are in
	// the layers from then on.
	saved bool
}

// SaveMsg asks the screen to save the changes that wait, as the one change
// that runs: Run saves them, and the screen gives the tabs what it returns.
type SaveMsg struct {
	Run func(ctx context.Context) SavedMsg
}

// SavedMsg is what a save returns: the versions whose php.ini it regenerated,
// or the error that stopped it. A failed rename returns both.
type SavedMsg struct {
	Result phpini.ApplyResult
	Err    error

	// wrote is true when the save had changes to write in the layers.
	wrote bool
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

// NoticeMsg is what the tabs tell the screen after a key, a save or a read,
// which the screen shows until the next key. A notice with Err is a failure of
// a use case, with the hint of the screen; any other says Text. A notice with
// both says in Text what was done before the error.
type NoticeMsg struct {
	Kind NoticeKind
	Text console.Text
	Err  error

	// Chain asks to show the chain of Err too, as the hint of an error that
	// phpv did not expect sends the user to it.
	Chain bool

	// Backups are the files that keep the php.ini that a save replaced, which
	// the notice says after what was done.
	Backups []string

	// Read is true for a notice of a read, which waits for the message that is
	// above the footer, so the result of a save is read first.
	Read bool
}

// ChangedMsg is what the tabs tell the screen after a save that wrote
// something: a layer or a php.ini. What the screen shows of the machine may be
// out of date from then on.
type ChangedMsg struct{}
