package matrix

import (
	"cmp"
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
// ext disable, ext reset, ini set and ini unset make, those of Extensions
// first, and each tab in the order of the names.
func (m Model) changes() []phpini.Change {
	var changes []phpini.Change

	for _, layer := range append([]string{globalLayer}, m.extensions.Versions...) {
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

// startApply applies every pending change of both tabs in one step, which
// runs as a command behind the spinner. Until it ends, no key does anything.
func (m Model) startApply() (Model, tea.Cmd) {
	m.applying = true

	return m, tea.Batch(m.spinner.Tick, m.applyCmd(m.changes()))
}

// applyCmd returns the command that calls ApplyChanges with changes, and
// force from the options.
func (m Model) applyCmd(changes []phpini.Change) tea.Cmd {
	return func() tea.Msg {
		result, err := m.opts.Service.ApplyChanges(m.ctx, changes, phpini.ApplyOptions{Force: m.opts.Force})

		return applyMsg{result: result, err: err}
	}
}

// applied takes what the apply returned. A success, and a failed rename,
// which comes after the layers were written, read the layers again; the
// pending changes clear when that read ends. Any other error stops the
// apply with nothing written, and the pending changes stay. The pending
// changes are still held when a success arrives, so they tell whether the
// apply wrote any layer. Either that wrote a layer or a php.ini, and a failed
// rename, which comes after the layers, leaves the matrix marked as changed.
func (m Model) applied(msg applyMsg) (Model, tea.Cmd) {
	if msg.err == nil {
		wroteLayers := len(m.pending) > 0
		m = m.success(msg.result, wroteLayers)
		m.changed = wroteLayers || len(msg.result.Versions) > 0

		return m.fit(), m.load(false)
	}

	m = m.failure(msg.err)

	if _, renamed := errors.AsType[*phpini.RenameError](msg.err); renamed {
		m.changed = true

		return m.fit(), m.load(false)
	}

	m.applying = false

	return m.fit(), nil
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

	minors := make(console.List, 0, len(result.Versions))
	for _, version := range result.Versions {
		minors = append(minors, version.Version)
	}

	return m.say(Done, "screen.applied", minors)
}
