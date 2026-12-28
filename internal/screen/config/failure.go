package config

import (
	"errors"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/screen/window"
)

// hinted returns the rule that gives the hint of an error of type E, found
// anywhere in the chain of the error it reads.
func hinted[E error](of func(E) console.Text) func(error) (console.Text, bool) {
	return func(err error) (console.Text, bool) {
		found, ok := errors.AsType[E](err)
		if !ok {
			return console.Text{}, false
		}

		return of(found), true
	}
}

// plain is the hint with the key and no argument.
func plain(key string) console.Text {
	return console.Text{Key: "screen." + key}
}

// screenHint returns the hint that the screen gives err, and false for an
// error that has none. A hint of the command line tells the user to run a
// command again, or names another command, and the screen has none to run: a
// user who follows it quits and loses every change that waits. So a hint of
// the screen names what to do in the screen, and says to press ctrl+s again.
// These are the errors that ApplyChanges returns to a screen, in the order of
// the messages that the command line gives them, so the hint belongs to the
// message before it. A php.ini edited by hand is none of them: the screen asks
// about it.
func screenHint(err error) (console.Text, bool) {
	rules := []func(error) (console.Text, bool){
		hinted(func(*phpexec.TimeoutError) console.Text { return plain("hint_php_timeout") }),
		hinted(func(*home.ReadOnlyError) console.Text { return plain("hint_read_only") }),
		hinted(func(*platform.WriteError) console.Text { return plain("hint_write_failed") }),
		hinted(func(*phpini.RenameError) console.Text { return plain("hint_not_renamed") }),
		hinted(func(*home.LockedError) console.Text { return plain("hint_locked") }),
		hinted(func(e *phpini.CheckError) console.Text {
			return console.Text{Key: "screen.hint_check", Args: []any{e.Version}}
		}),
		hinted(func(*phpini.LayerError) console.Text { return plain("hint_layer_invalid") }),
		hinted(func(e *phpini.MissingDLLError) console.Text {
			return console.Text{Key: "screen.hint_missing_dll", Args: []any{e.Extension, e.Version}}
		}),
		hinted(func(*phpini.NotInstalledError) console.Text { return plain("hint_not_installed") }),
		hinted(func(*phpini.PHPError) console.Text { return plain("hint_php_failed") }),
	}

	for _, rule := range rules {
		if found, ok := rule(err); ok {
			return found, true
		}
	}

	return console.Text{}, false
}

// failure returns the notice of an error: the error, with the hint of the
// screen. An error with no hint of its own, which includes the one that phpv
// did not expect, says to press ctrl+s to try again, and asks the screen to
// show its chain.
func failure(err error) window.NoticeMsg {
	hint, found := screenHint(err)
	if !found {
		hint = plain("hint_retry")
	}

	return window.NoticeMsg{Kind: window.Problem, Err: &console.HintedError{Err: err, Hint: hint}, Chain: !found}
}
