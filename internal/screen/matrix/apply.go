package matrix

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// changes returns the pending cells as one phpini.Change for each layer
// that a cell touches: the global layer first, then each version in the
// order of the columns. A change holds the edits that phpv ext enable,
// ext disable, ini set and ini unset make, and the one that takes a name out
// of a layer, those of Extensions first, and each tab in the order of the
// names.
func (m Model) changes() []phpini.Change {
	var changes []phpini.Change

	for _, layer := range m.layers() {
		if edits := m.editsOf(layer); len(edits) > 0 {
			version := layer
			if layer == globalLayer {
				version = ""
			}

			changes = append(changes, phpini.Change{Version: version, Edits: edits})
		}
	}

	return changes
}

// editsOf returns the edits of the pending cells of layer.
func (m Model) editsOf(layer string) []phpini.Edit {
	var keys []cellKey

	for key := range m.pending {
		if key.layer == layer {
			keys = append(keys, key)
		}
	}

	slices.SortFunc(keys, func(a, b cellKey) int {
		return cmp.Or(cmp.Compare(a.face, b.face), strings.Compare(a.name, b.name))
	})

	edits := make([]phpini.Edit, 0, len(keys))
	for _, key := range keys {
		edits = append(edits, editOf(key, m.pending[key]))
	}

	return edits
}

// editOf returns the edit that gives the cell key what change says.
func editOf(key cellKey, change pendingCell) phpini.Edit {
	if key.face == Settings {
		if change.value == nil {
			return phpini.RemoveSetting{Directive: key.name}
		}

		return phpini.SetSetting{Directive: key.name, Value: *change.value}
	}

	switch change.state {
	case phpini.ExtensionOn:
		return phpini.SetExtension{Name: key.name, On: true}
	case phpini.ExtensionOff:
		return phpini.SetExtension{Name: key.name, On: false}
	case phpini.ExtensionInherit:
	}

	return phpini.RemoveExtension{Name: key.name}
}

// Overwrite applies the pending changes again, over the php.ini files that
// someone edited by hand, which keeps a backup of each.
func (m Model) Overwrite() (Model, tea.Cmd) {
	return m.startApply(true)
}

// startApply asks the screen to apply every pending change of both tabs in one
// step, over the php.ini files edited by hand when force says so. Until it
// ends, behind the spinner, only the keys that move do anything.
func (m Model) startApply(force bool) (Model, tea.Cmd) {
	m.applying = true
	changes := m.changes()

	run := func(ctx context.Context) AppliedMsg {
		result, err := m.opts.Service.ApplyChanges(ctx, changes, phpini.ApplyOptions{Force: force})

		return AppliedMsg{Result: result, Err: err, wrote: len(changes) > 0}
	}

	return m, tea.Batch(m.spinner.Tick, func() tea.Msg { return ApplyMsg{Run: run} })
}

// applied takes what the apply returned. A success, and a failed rename,
// which comes after the layers were written, read the layers again; the
// pending changes clear when that read ends. Any other error stops the
// apply with nothing written, and the pending changes stay, with nothing to
// tell when the user was who stopped it. An apply that wrote a layer or a
// php.ini, and a failed rename, leave the matrix marked as changed.
func (m Model) applied(msg AppliedMsg) (Model, tea.Cmd) {
	_, renamed := errors.AsType[*phpini.RenameError](msg.Err)

	switch {
	case msg.Err == nil:
		m = m.success(msg.Result, msg.wrote)
		m.changed = msg.wrote || len(msg.Result.Versions) > 0
	case renamed:
		m = m.partial(msg)
		m.changed = true
	default:
		m.applying = false

		if !errors.Is(msg.Err, context.Canceled) {
			m = m.failure(msg.Err)
		}

		return m.fit(), nil
	}

	m.written = true

	return m.fit(), m.load(false)
}

// success returns the matrix with the notice of an apply that ended: the
// versions whose php.ini it regenerated. When it regenerated none, it says
// what it did and no more: an apply of pending changes wrote the layers, and
// one of none looked for a php.ini that was missing or behind the layers, and
// left every other as it was, a hand-edited one included.
func (m Model) success(result phpini.ApplyResult, wroteLayers bool) Model {
	switch {
	case len(result.Versions) == 0 && wroteLayers:
		return m.say(Done, "screen.applied_to_layers")
	case len(result.Versions) == 0:
		return m.say(Done, "screen.nothing_changed")
	}

	m = m.say(Done, "screen.applied", writtenMinors(result))
	m.notice.Backups = backupNames(result)

	return m
}

// partial returns the matrix with the notice of an apply that could not replace
// a php.ini: its error, after what it did write.
func (m Model) partial(msg AppliedMsg) Model {
	m = m.failure(msg.Err)
	m.notice.Backups = backupNames(msg.Result)

	switch written := writtenMinors(msg.Result); {
	case len(written) > 0:
		m.notice.Text = console.Text{Key: "screen.applied", Args: []any{written}}
	case msg.wrote:
		m.notice.Text = console.Text{Key: "screen.applied_to_layers"}
	}

	return m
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

// backupNames returns the backup of the old php.ini of each version of result,
// "" for one that needed none.
func backupNames(result phpini.ApplyResult) []string {
	names := make([]string, len(result.Versions))
	for i, version := range result.Versions {
		names[i] = version.BackupName
	}

	return names
}
