package config

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpmanual"
)

// loadedMsg is what the read of the layers returns: what every installed
// version has, or the error that stopped it.
type loadedMsg struct {
	err        error
	extensions phpini.LoadedExtensions
	settings   phpini.SettingList
	manual     *phpmanual.Manual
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

// NoticeMsg is what the tabs tell the screen after a key or a read, which the
// screen shows until the next key. A notice with Err is a failure of a use
// case; any other says Text.
type NoticeMsg struct {
	Kind NoticeKind
	Text console.Text
	Err  error
}

// FailedMsg is what the tabs tell the screen when the layers could not be read
// and they have none to show. Err returns the same error until the next read.
type FailedMsg struct {
	Err error
}
