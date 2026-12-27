package syncwindow

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/window"
)

// overwriteMsg tells the window that the user said yes to writing again the
// php.ini that someone edited by hand, which stopped a save.
type overwriteMsg struct{}

// savedRun is what a save of the window returns: what the save of the lists
// returned, and then what the project says, or why it could not be read.
type savedRun struct {
	lists config.SavedMsg
	reread
}

// save runs the save that the lists ask for as the change of the window: it
// saves, and then reads the project again.
func (m Model) save(msg config.SaveMsg) (Model, tea.Cmd) {
	opts, after := m.opts, &savedRun{}
	setup := window.Setup{Columns: m.width, Translator: opts.Translator, Color: opts.Color, Cancelable: true}

	running, cmd := window.Start(m.ctx, setup, func(ctx context.Context, _ *console.Console, _ func(string)) error {
		after.lists = msg.Run(ctx)

		if after.err = ctx.Err(); after.err == nil {
			after.report, after.err = opts.Projects.Inspect(ctx, project.Request{Dir: opts.Dir, AllowNone: true, Applied: true})
		}

		return after.lists.Err
	})
	m.saving, m.saved = running, after

	return m, cmd
}

// overwrite saves again, over the php.ini that someone edited by hand.
func (m Model) overwrite() (Model, tea.Cmd) {
	var cmd tea.Cmd

	m.config, cmd = m.config.Overwrite()

	return m, cmd
}

// ended takes the end of the save. A php.ini edited by hand asks whether to
// write it again. The lists tell any other failure, which stays as the last
// one, and after a success the window says what was saved and what the project
// still lacks. When the project cannot be read any more, the window ends.
func (m Model) ended(msg window.FinishedMsg) (Model, tea.Cmd) {
	m.saving.Close(nil)
	m.saving = window.Work{}

	after := m.saved
	saved := after.lists
	saved.Err = msg.Err

	if edited, ok := errors.AsType[*phpini.EditedError](msg.Err); ok {
		return m.askOverwrite(edited.Files)
	}

	m, cmd := m.forward(saved)
	_, renamed := errors.AsType[*phpini.RenameError](msg.Err)

	switch {
	case errors.Is(msg.Err, context.Canceled):
		return m, cmd
	case msg.Err != nil && !renamed:
		m.last = msg.Err

		return m, cmd
	case after.err != nil:
		m.failed = endOf(msg.Err, after.err)

		return m, tea.Quit
	}

	m.last = msg.Err

	minor := m.report.PHP.Minor
	m.report, m.told = after.report, false

	said := false
	if !renamed {
		m, said = m.tellSaved(minor, saved.Result)
	}

	if !said {
		m = m.warnChanged(minor)
	}

	m, read := m.followed(minor)

	return m, tea.Batch(cmd, read)
}

// askOverwrite asks whether to write again the php.ini of files, which someone
// edited by hand and which stopped the save: nothing was written, and the lists
// keep what waits. A question that is open keeps its turn.
func (m Model) askOverwrite(files []phpini.EditedFile) (Model, tea.Cmd) {
	m, cmd := m.forward(config.SavedMsg{Err: context.Canceled})

	versions := make(console.Names, len(files))
	for i, file := range files {
		versions[i] = file.Version
	}

	asked := console.Text{
		Key:  m.opts.Translator.Plural("screen.edited_question", len(files)),
		Args: []any{versions.In(m.opts.Translator)},
	}
	yes := func() tea.Msg { return overwriteMsg{} }
	m.strip = m.strip.Tell(&window.Notice{Question: &window.Question{Text: asked, Yes: yes}})

	return m, cmd
}

// tellSaved says above the footer what the save of the version minor did: that
// it is saved and what the project still lacks, and an error for each extension
// that PHP could not load. With nothing written and nothing left out, it says
// that nothing needed to change. It reports whether it said that the version is
// saved, with what comes after it.
func (m Model) tellSaved(minor string, result phpini.ApplyResult) (Model, bool) {
	written := false

	var backups []string

	for _, version := range result.Versions {
		written = written || version.Written
		backups = append(backups, version.BackupName)
	}

	lines := m.look().Printed(func(out *console.Console) error {
		switch {
		case written:
			if err := out.Done("screen.sync_saved", minor, m.afterSave(minor)); err != nil {
				return err
			}
		case len(result.NotLoaded) == 0:
			return out.Done("screen.nothing_changed")
		}

		if err := phpini.PrintBackups(out, backups); err != nil {
			return err
		}

		return project.PrintNotLoaded(out, m.opts.Translator, result.NotLoaded)
	})
	m.strip = m.strip.Tell(&window.Notice{Printed: window.WithoutBlankTop(lines)})

	return m, written
}

// afterSave returns what the result of a save of the version minor says after
// that it is saved: what the project still lacks. The report read after the
// save is of another PHP when another terminal changed the active one
// meanwhile, so it says that instead, and nothing with no active PHP.
func (m Model) afterSave(minor string) any {
	switch active := m.report.PHP.Minor; active {
	case minor:
		return project.Lacking(m.report)
	case "":
		return ""
	default:
		return phpChanged(active)
	}
}

// phpChanged is what the window says when another terminal made minor the
// active version.
func phpChanged(minor string) console.Text {
	return console.Text{Key: "screen.sync_php_changed", Args: []any{minor}}
}

// warnChanged says, when nothing else is above the footer, that another
// terminal made another version the active one while minor was being saved.
func (m Model) warnChanged(minor string) Model {
	active := m.report.PHP.Minor
	if active == minor || active == "" {
		return m
	}

	warning := window.NoticeMsg{Kind: window.Warning, Text: phpChanged(active)}
	m.strip = m.strip.Later(&window.Notice{Say: warning})

	return m
}

// followed gives the lists what the project asks for after a save of the
// version minor. Another terminal may have changed the active PHP meanwhile:
// the window then shows the lists of the new one.
func (m Model) followed(minor string) (Model, tea.Cmd) {
	active := m.report.PHP.Minor

	switch active {
	case minor:
		rows := asked(m.opts.Translator, m.report)
		for i := range rows {
			rows[i].Propose = false
		}

		m.config = m.config.Asks(config.Project{Minor: minor, Asked: rows})

		return m, nil
	case "":
		m, read := m.relisted()
		m, box := m.openBox(true)

		return m, tea.Batch(read, box)
	}

	return m.relisted()
}
