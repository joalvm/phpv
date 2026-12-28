// Package window holds what the two windows of phpv share: the full screen and
// the window of phpv sync. It runs the change under way in the background,
// shows what it tells and asks above the footer, lists the keys, frames the
// rows between a title and a footer, and scrolls what does not fit. It knows
// nothing of tabs, versions or Composer: each window gives it its keys, its
// texts and the function that changes something.
package window

import (
	"context"
	"io"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

// Work is the change that a window runs, if it runs one, and what it has told
// so far. The zero Work runs none.
type Work struct {
	// Change is the change that runs, or nil.
	Change *Change

	// Progress is how far the download of the change is.
	Progress download.Progress

	// Asked is the question that the change put to the user and that the
	// window has not shown yet, or nil.
	Asked *AskMsg

	// Said is the last line that the change said.
	Said string

	// Spinner turns while the change runs.
	Spinner spinner.Model
}

// Setup is what a change runs on.
type Setup struct {
	// Feed gives the change the progress of the downloads that the services
	// report, or is nil for none.
	Feed *Feed

	// Columns is the width of the terminal.
	Columns int

	// Translator and Color make the console of the change.
	Translator *i18n.Translator
	Color      bool

	// Cancelable is false for a change that phpv never stops halfway, which
	// a user who quits waits for.
	Cancelable bool
}

// Run changes something: it prints on out, which is as wide as the terminal and
// asks its questions through the window, and gives say each line that it wants
// the window to show while it runs.
type Run func(ctx context.Context, out *console.Console, say func(line string)) error

// Start runs run in the background, and returns the work that shows it.
func Start(ctx context.Context, setup Setup, run Run) (Work, tea.Cmd) {
	c := newChange(ctx, setup)

	width := func() int { return int(c.columns.Load()) }
	out := console.New(console.Options{
		Stdout:      io.Discard,
		Stderr:      io.Discard,
		Translator:  setup.Translator,
		Color:       setup.Color,
		StderrColor: setup.Color,
		Width:       width,
		StderrWidth: width,
		Asker:       c.ask,
	})

	setup.Feed.attach(c)
	work := Work{Change: c, Spinner: spinner.New()}

	return work, tea.Batch(c.run(run, out), c.Listen(), work.Spinner.Tick)
}

// Running reports whether a change runs.
func (w Work) Running() bool {
	return w.Change != nil
}

// Cancelable reports whether the change that runs can be stopped halfway.
func (w Work) Cancelable() bool {
	return w.Change == nil || w.Change.cancelable
}

// Update takes what the change that runs tells the window: how far its
// download is, a question, a line, or a tick of its spinner. A message of a
// change that ended does nothing.
func (w Work) Update(msg tea.Msg) (Work, tea.Cmd) {
	switch msg := msg.(type) {
	case ProgressMsg:
		if msg.Change == w.Change {
			w.Progress = msg.Progress

			return w, w.Change.Listen()
		}
	case AskMsg:
		if msg.Change == w.Change {
			w.Asked = &msg

			return w, w.Change.Listen()
		}
	case SaidMsg:
		if msg.Change == w.Change {
			w.Said = strings.TrimSpace(msg.Line)

			return w, w.Change.Listen()
		}
	case spinner.TickMsg:
		return w.tick(msg)
	}

	return w, nil
}

// tick turns the spinner of the change that runs.
func (w Work) tick(msg spinner.TickMsg) (Work, tea.Cmd) {
	if w.Change == nil {
		return w, nil
	}

	var cmd tea.Cmd

	w.Spinner, cmd = w.Spinner.Update(msg)

	return w, cmd
}

// Ends reports whether msg is the end of the change that runs.
func (w Work) Ends(msg FinishedMsg) bool {
	return msg.Change == w.Change
}

// Close releases the change that ended and takes it off feed.
func (w Work) Close(feed *Feed) {
	if w.Change == nil {
		return
	}

	w.Change.cancel()
	feed.detach(w.Change)
}

// Stop stops the change that runs, if one does, and waits until it has
// returned.
func (w Work) Stop() {
	if w.Change != nil {
		w.Change.stop()
	}
}

// Stopping returns the command that stops the change that runs and tells the
// window when it has.
func (w Work) Stopping() tea.Cmd {
	change := w.Change
	if change == nil {
		return nil
	}

	return func() tea.Msg {
		change.stop()

		return StoppedMsg{}
	}
}

// Resize tells the console of the change that runs how wide the terminal is.
func (w Work) Resize(columns int) {
	if w.Change != nil {
		w.Change.columns.Store(int64(columns))
	}
}
