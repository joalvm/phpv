package config

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/window"
)

// Busy reports whether a save runs, or the read of the layers that it wrote.
func (m Model) Busy() bool {
	return m.saving
}

// Overwrite saves the changes that wait again, over the php.ini files that
// someone edited by hand, which keeps a backup of each.
func (m Model) Overwrite() (Model, tea.Cmd) {
	return m.save(phpini.ApplyOptions{Force: true})
}

// save asks the screen to save every change that waits, of both tabs and every
// scope, in one step, as options say. With none it brings up to date each
// php.ini that is behind. Until it ends, behind the spinner, only the keys
// that move do anything.
func (m Model) save(options phpini.ApplyOptions) (Model, tea.Cmd) {
	service, changes := m.opts.Service, m.changes()
	options.Force = options.Force || m.opts.Force
	options.LeaveNotLoaded = m.opts.Project != nil

	run := func(ctx context.Context) SavedMsg {
		result, err := service.ApplyChanges(ctx, changes, options)

		return SavedMsg{Result: result, Err: err, wrote: len(changes) > 0}
	}

	m.saving = true

	return m.fit(), tea.Batch(m.spinner.Tick, func() tea.Msg { return SaveMsg{Run: run} })
}

// changes returns the changes that wait as one phpini.Change for each scope
// that has one: every version first, and then each version from the oldest.
// The edits of extensions go first, and each tab in the order of the names.
func (m Model) changes() []phpini.Change {
	var changes []phpini.Change

	for _, scope := range append([]string{""}, m.extensions.Versions...) {
		if edits := m.editsOf(scope); len(edits) > 0 {
			changes = append(changes, phpini.Change{Version: scope, Edits: edits})
		}
	}

	return changes
}

// editsOf returns the edits of the changes of scope.
func (m Model) editsOf(scope string) []phpini.Edit {
	rows := slices.DeleteFunc(slices.Collect(maps.Keys(m.pending)), func(at changeKey) bool { return at.scope != scope })
	slices.SortFunc(rows, func(a, b changeKey) int {
		return cmp.Or(cmp.Compare(a.face, b.face), strings.Compare(a.name, b.name))
	})

	edits := make([]phpini.Edit, 0, len(rows))
	for _, at := range rows {
		edits = append(edits, m.pending[at].edit(at))
	}

	return edits
}

// edit returns the edit that saves the change of the row of at: the one that
// phpv ext enable and disable, ini set and ini unset make.
func (c change) edit(at changeKey) phpini.Edit {
	switch {
	case at.face == Extensions:
		return phpini.TurnExtension{Name: at.name, On: c.on}
	case c.value == nil:
		return phpini.RemoveSetting{Directive: at.name}
	}

	return phpini.SetSetting{Directive: at.name, Value: *c.value}
}

// saved takes what a save returned. A success, and a failed rename, which
// comes after the layers were written, read the layers again, and the changes
// wait no more when that read ends. Any other error stops the save with
// nothing written, and the changes stay, with nothing to tell when the user
// was who stopped it.
func (m Model) saved(msg SavedMsg) (Model, tea.Cmd) {
	_, renamed := errors.AsType[*phpini.RenameError](msg.Err)

	if msg.Err != nil && !renamed {
		m.saving = false
		if errors.Is(msg.Err, context.Canceled) {
			return m.fit(), nil
		}

		return m.fit(), noticed(failure(msg.Err))
	}

	var cmds []tea.Cmd
	if m.opts.Project == nil || msg.Err != nil {
		cmds = append(cmds, noticed(outcome(msg)))
	}

	if msg.wrote || len(msg.Result.Versions) > 0 {
		cmds = append(cmds, func() tea.Msg { return ChangedMsg{} })
	}

	return m, tea.Batch(append(cmds, m.readSaved())...)
}

// outcome returns the notice of a save that wrote what it could: the versions
// whose php.ini it regenerated, and after a failed rename, its error too. When
// it regenerated none without an error, it says that none needed it.
func outcome(msg SavedMsg) window.NoticeMsg {
	said := window.NoticeMsg{Kind: window.Done}
	if msg.Err != nil {
		said = failure(msg.Err)
	}

	for _, version := range msg.Result.Versions {
		said.Backups = append(said.Backups, version.BackupName)
	}

	switch written := writtenMinors(msg.Result); {
	case len(written) > 0:
		said.Text = console.Text{Key: "screen.applied", Args: []any{written}}
	case msg.Err == nil:
		said.Text = console.Text{Key: "screen.nothing_changed"}
	}

	return said
}

// writtenMinors returns the versions of result whose php.ini was written.
func writtenMinors(result phpini.ApplyResult) console.List {
	var minors console.List

	for _, version := range result.Versions {
		if version.Written {
			minors = append(minors, version.Version)
		}
	}

	return minors
}

// readSaved returns the command of the read that follows a save.
func (m Model) readSaved() tea.Cmd {
	load := m.load()

	return func() tea.Msg {
		msg := load()
		if read, ok := msg.(LoadedMsg); ok {
			read.saved = true

			return read
		}

		return msg
	}
}

// noticed returns the command that gives the screen what is said.
func noticed(said window.NoticeMsg) tea.Cmd {
	return func() tea.Msg { return said }
}
