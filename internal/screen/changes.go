package screen

import (
	"context"
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/window"
)

// Feed carries the progress of the downloads that the services report to the
// change that the screen runs.
type Feed = window.Feed

// work is the change that the screen runs, if it runs one, and what the rows
// that it changes show.
type work struct {
	window.Work

	// rows are the rows that show that they change, by the name that their tab
	// gives them.
	rows []string

	// after returns what Extensions and Settings get when a save ends, with an
	// error or with none. It is nil for any other change, whose end the screen
	// tells.
	after func(err error) tea.Msg

	// again is how a save or an update runs again over the php.ini files that
	// someone edited by hand, when a yes asks for it, or nil for a change that
	// writes none.
	again againMsg

	// composer is what the tab Composer shows of a change of its own, or nil.
	composer *composerWork
}

// changes reports whether a change that runs is on the row called name.
func (m Model) changes(name string) bool {
	return m.working() && slices.Contains(m.work.rows, name)
}

// working reports whether a change runs, which a save does until the layers
// are read again.
func (m Model) working() bool {
	return m.work.Running() || m.config.Busy()
}

// setup returns what a change of the screen runs on: one that can be stopped.
func (m Model) setup() window.Setup {
	return window.Setup{
		Feed:       m.opts.Feed,
		Columns:    m.width,
		Translator: m.opts.Translator,
		Color:      m.opts.Color,
		Cancelable: true,
	}
}

// start runs change in the background, and shows rows as changing.
func (m Model) start(rows []string, change func(ctx context.Context, out *console.Console) error) (Model, tea.Cmd) {
	return m.run(rows, m.setup(), func(ctx context.Context, out *console.Console, _ func(string)) error {
		return change(ctx, out)
	})
}

// run runs change on setup in the background, and shows rows as changing.
func (m Model) run(rows []string, setup window.Setup, change window.Run) (Model, tea.Cmd) {
	running, cmd := window.Start(m.ctx, setup, change)
	m.work = work{Work: running, rows: rows}

	return m, cmd
}

// saveChanges saves the changes of Extensions and Settings as the change that
// runs.
func (m Model) saveChanges(msg config.SaveMsg) (Model, tea.Cmd) {
	var saved config.SavedMsg

	m, cmd := m.start(nil, func(ctx context.Context, _ *console.Console) error {
		saved = msg.Run(ctx)

		return saved.Err
	})

	m.work.after = func(err error) tea.Msg {
		saved.Err = err

		return saved
	}
	m.work.again = func(m Model) (Model, tea.Cmd) {
		var cmd tea.Cmd

		m.config, cmd = m.config.Overwrite()

		return m, cmd
	}

	return m, cmd
}

// heard takes what the running change tells the screen.
func (m Model) heard(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	m.work.Work, cmd = m.work.Update(msg)

	return m, cmd
}

// finished takes the end of the change: its last block is the message, or its
// error when it failed, and every tab that shows what the change touches has to
// read again. A change that was stopped says nothing, a save tells its own
// end, and a save or an update that stopped at a php.ini edited by hand asks
// about it.
func (m Model) finished(msg window.FinishedMsg) (Model, tea.Cmd) {
	if !m.work.Ends(msg) {
		return m, nil
	}

	ended := m.work
	ended.Close(m.opts.Feed)
	m.work = work{}

	if edited, ok := errors.AsType[*phpini.EditedError](msg.Err); ok && ended.again != nil {
		return m.askOverwrite(edited.Files, ended.after, ended.again)
	}

	if ended.after != nil {
		return m.forward(ended.after(msg.Err))
	}

	if result := resultOf(msg); result != nil {
		m = m.tell(result)
	}

	m.diagnosis.abandon()
	m.versions.abandon()
	m.composer.abandon()
	m = m.addEnded(ended.composer, msg.Err)

	return m, tea.Batch(m.readHeader(), m.config.Reload())
}

// resultOf returns the notice for the end of a change: what the change printed
// after its steps and the error that ended it, with the message and the hint
// of its command. A change that failed with no result and no warning to tell
// shows its error alone.
func resultOf(msg window.FinishedMsg) *window.Notice {
	failed := msg.Err != nil && !errors.Is(msg.Err, console.ErrIncomplete)

	switch {
	case errors.Is(msg.Err, context.Canceled):
		return nil
	case failed && msg.Outcome:
		return &window.Notice{Printed: msg.Closing, Say: window.NoticeMsg{Err: msg.Err}}
	case failed:
		return &window.Notice{Say: window.NoticeMsg{Err: msg.Err}}
	case len(msg.Closing) > 0:
		return &window.Notice{Printed: msg.Closing}
	}

	return nil
}
