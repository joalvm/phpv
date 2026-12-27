package syncwindow

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/window"
	"github.com/joalvm/phpv/internal/versions"
)

// changeMsg tells the window that the user said yes to changing PHP over the
// changes that the lists have and are not saved.
type changeMsg struct {
	choice project.PHPChoice
}

// reread is what the project says after a change of PHP, or why it could not
// be read.
type reread struct {
	report project.Report
	err    error
}

// choose does what Enter does with the choice of the cursor. The active PHP
// only closes the box. Over changes of the lists that are not saved, it asks
// first, and a yes drops them.
func (m Model) choose() (Model, tea.Cmd) {
	choice, found := m.chosen()

	switch {
	case !found:
		return m, nil
	case choice.Step == project.StepStay:
		return m.closeBox()
	case m.config.Changed():
		m.strip = m.strip.Ask(window.Question{
			Text: console.Text{Key: "screen.sync_change_php_question"},
			Yes:  func() tea.Msg { return changeMsg{choice: choice} },
		})

		return m, nil
	}

	return m.change(choice)
}

// change installs, updates and activates the version of choice in the
// background, as phpv install, phpv update and phpv use do, and then reads the
// project again.
func (m Model) change(choice project.PHPChoice) (Model, tea.Cmd) {
	opts, after := m.opts, &reread{}
	setup := window.Setup{Feed: opts.Feed, Columns: m.width, Translator: opts.Translator, Color: opts.Color, Cancelable: true}

	running, cmd := window.Start(m.ctx, setup, func(ctx context.Context, out *console.Console, _ func(string)) error {
		service := func() (*versions.Service, error) { return opts.Versions, nil }
		err := switchPHP(ctx, versions.NewChanger(opts.Translator, out, service, opts.Errors), choice)

		if after.err = ctx.Err(); after.err == nil {
			after.report, after.err = opts.Projects.Inspect(ctx, project.Request{Dir: opts.Dir, AllowNone: true})
		}

		return err
	})
	m.box.work, m.box.changing, m.box.after = running, choice, after

	return m, cmd
}

// switchPHP brings the version of choice, and makes it the active one.
func switchPHP(ctx context.Context, changer versions.Changer, choice project.PHPChoice) error {
	var err error

	switch choice.Step {
	case project.StepInstall:
		err = changer.Install(ctx, choice.Minor)
	case project.StepUpdate:
		err = changer.Update(ctx, choice.Minor)
	case project.StepStay, project.StepUse:
	}

	if err != nil {
		return err
	}

	return changer.Use(ctx, choice.Minor)
}

// changed takes the end of the change of PHP. When it worked, the box closes,
// the lists are read again with what the new PHP proposes, and the window says
// what was done and then what the change warned about. When it failed, the box
// stays open over the error. When the project cannot be read any more, the
// window ends with why the change failed or, without that, why it cannot.
func (m Model) changed(msg window.FinishedMsg) (Model, tea.Cmd) {
	if !m.box.work.Ends(msg) {
		return m, nil
	}

	m.box.work.Close(m.opts.Feed)
	m.box.work = window.Work{}

	after := m.box.after

	switch {
	case errors.Is(msg.Err, context.Canceled), errors.Is(after.err, context.Canceled):
		return m, nil
	case after.err != nil:
		m.failed = endOf(msg.Err, after.err)

		return m, tea.Quit
	}

	minor := m.report.PHP.Minor
	m.report, m.told, m.last = after.report, false, msg.Err

	if msg.Err != nil {
		return m.failedChange(msg, minor)
	}

	done := console.Text{Key: m.box.changing.Done, Args: []any{m.report.PHP.Version}}
	m.strip = m.strip.Tell(&window.Notice{Say: window.NoticeMsg{Text: done}})

	if len(msg.Closing) > 0 {
		m.strip = m.strip.Later(&window.Notice{Printed: msg.Closing})
	}

	m, read := m.relisted()
	m, stale := m.closeBox()

	return m, tea.Batch(stale, read)
}

// endOf returns what ends a window whose project cannot be read after a change,
// as unread tells: why the change failed, when it did and says so.
func endOf(changed, unread error) error {
	if changed == nil || errors.Is(changed, console.ErrIncomplete) {
		return unread
	}

	return changed
}

// relisted reads the layers again in new lists, of the PHP of the report.
func (m Model) relisted() (Model, tea.Cmd) {
	m.config = m.lists().Show(m.tab)

	return m, m.config.Init()
}

// failedChange shows the error of a change over the box, which lists the
// versions again, since the change may have installed one before it failed,
// with the cursor where it was. A change that failed may still have left another
// PHP active than minor, the one before it, whose lists are read then.
func (m Model) failedChange(msg window.FinishedMsg, minor string) (Model, tea.Cmd) {
	if notice := window.ResultOf(msg); notice != nil {
		m.strip = m.strip.Tell(notice)
	}

	var read tea.Cmd
	if m.report.PHP.Minor != minor {
		m, read = m.relisted()
	}

	cursor := m.box.cursor

	m, cmd := m.listed()
	m.box.cursor = min(cursor, max(len(m.box.choices.Choices)-1, 0))

	return m, tea.Batch(read, cmd)
}
