package syncwindow

import (
	"cmp"
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/window"
)

// leaveMsg tells the window that the user said yes to leaving while a change
// runs.
type leaveMsg struct{}

// Run opens the window on opts.Stdout and returns when the user leaves it, or
// when ctx ends. A change that runs then is stopped and waited for. It returns
// why the window could not go on or, without that, why its last change failed.
func Run(ctx context.Context, opts Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	programOpts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(opts.Stdin), tea.WithOutput(opts.Stdout)}
	if !opts.Color {
		programOpts = append(programOpts, tea.WithColorProfile(colorprofile.Ascii))
	}

	final, err := tea.NewProgram(New(ctx, opts), programOpts...).Run()

	last, ok := final.(Model)
	if ok {
		last.box.work.Stop()
		last.saving.Stop()
	}

	if err != nil {
		return fmt.Errorf("run the window of phpv sync: %w", err)
	}

	if !ok {
		return fmt.Errorf("run the window of phpv sync: the last model is a %T", final)
	}

	return cmp.Or(last.failed, last.last)
}

// running reports whether a change of the window runs: one of PHP, or a save
// until the lists are read again.
func (m Model) running() bool {
	return m.box.work.Running() || m.saving.Running() || m.config.Busy()
}

// quit leaves the window. It asks first when a change runs, or when the user
// changed what the lists propose.
func (m Model) quit() (Model, tea.Cmd) {
	switch {
	case m.running():
		return m.askToLeave("screen.quit_working", func() tea.Msg { return leaveMsg{} })
	case m.config.Changed():
		return m.askToLeave("screen.sync_quit_changed", tea.Quit)
	}

	return m, tea.Quit
}

// askToLeave asks the text of key, and does yes when the user answers yes.
func (m Model) askToLeave(key string, yes tea.Cmd) (Model, tea.Cmd) {
	m.strip = m.strip.Ask(window.Question{Text: console.Text{Key: key}, Yes: yes})

	return m, nil
}

// leave ends the window without asking, once the change that runs is stopped.
func (m Model) leave() (Model, tea.Cmd) {
	switch {
	case m.box.work.Running():
		return m, m.box.work.Stopping()
	case m.saving.Running():
		return m, m.saving.Stopping()
	}

	return m, tea.Quit
}
