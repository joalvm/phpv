package matrix

import (
	"errors"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

// hint is the text that the screen gives an error in place of the hint of
// the command line: the key of the text, and what it holds.
type hint struct {
	key  string
	args []any
}

// hinted returns the rule that gives the hint of an error of type E, found
// anywhere in the chain of the error it reads.
func hinted[E error](of func(E) hint) func(error) (hint, bool) {
	return func(err error) (hint, bool) {
		found, ok := errors.AsType[E](err)
		if !ok {
			return hint{}, false
		}

		return of(found), true
	}
}

// plain is the hint with the key and no argument.
func plain(key string) hint {
	return hint{key: "screen." + key}
}

// screenHint returns the hint that the screen gives err, and false for an
// error that has none. A hint of the command line tells the user to run a
// command again, or names another command, and the screen has none to run:
// a user who follows it quits and loses every pending change. So a hint
// of the screen names what to do in the screen, and says to press ctrl+s
// again. Only a hand-edited php.ini cannot be settled in the screen, and
// its hint says how to leave it. These are the errors that ApplyChanges
// returns to a screen, in the order of the messages that the command line gives
// them, so the hint belongs to the message before it.
func screenHint(err error) (hint, bool) {
	rules := []func(error) (hint, bool){
		hinted(func(*phpexec.TimeoutError) hint { return plain("hint_php_timeout") }),
		hinted(func(*home.ReadOnlyError) hint { return plain("hint_read_only") }),
		hinted(func(*platform.WriteError) hint { return plain("hint_write_failed") }),
		hinted(func(*phpini.EditedError) hint { return plain("hint_edited") }),
		hinted(func(*phpini.RenameError) hint { return plain("hint_not_renamed") }),
		hinted(func(*home.LockedError) hint { return plain("hint_locked") }),
		hinted(func(e *phpini.CheckError) hint { return hint{"screen.hint_check", []any{e.Version}} }),
		hinted(func(*phpini.LayerError) hint { return plain("hint_layer_invalid") }),
		hinted(func(e *phpini.MissingDLLError) hint {
			return hint{"screen.hint_missing_dll", []any{e.Extension, e.Version, console.Text{Key: "phpini.cell_missing"}}}
		}),
		hinted(func(*phpini.NotInstalledError) hint { return plain("hint_not_installed") }),
		hinted(func(*phpini.PHPError) hint { return plain("hint_php_failed") }),
	}

	for _, rule := range rules {
		if found, ok := rule(err); ok {
			return found, true
		}
	}

	return hint{}, false
}

// failure returns the matrix with the notice of an error: the error, with the
// hint of the screen. An error with no hint of its own, which includes the
// one that phpv did not expect, says to press ctrl+s to try again, and asks
// the screen to show its error chain.
func (m Model) failure(err error) Model {
	notice := NoticeMsg{Kind: Problem}

	if given, found := screenHint(err); found {
		notice.Err = &console.HintedError{Err: err, Hint: console.Text{Key: given.key, Args: given.args}}
	} else {
		notice.Err = &console.HintedError{Err: err, Hint: console.Text{Key: "screen.hint_retry"}}
		notice.Chain = true
	}

	m.notice = &notice

	return m
}
