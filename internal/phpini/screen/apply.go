package screen

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpini"
)

// changes returns the pending cells as one phpini.Change for each layer
// that a cell touches: the global layer first, then each version in the
// order of the columns. A change holds the edits that phpv ext enable,
// ext disable, ext reset, ini set and ini unset make, those of Extensions
// first, and each tab in the order of the names.
func (m model) changes() []phpini.Change {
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
func (m model) editsOf(layer string) []phpini.Edit {
	var keys []cellKey

	for key := range m.pending {
		if key.layer == layer {
			keys = append(keys, key)
		}
	}

	slices.SortFunc(keys, func(a, b cellKey) int {
		return cmp.Or(cmp.Compare(a.tab, b.tab), strings.Compare(a.name, b.name))
	})

	edits := make([]phpini.Edit, 0, len(keys))
	for _, key := range keys {
		edits = append(edits, editOf(key, m.pending[key]))
	}

	return edits
}

// editOf returns the edit that gives the cell key what change says.
func editOf(key cellKey, change pendingCell) phpini.Edit {
	if key.tab == tabSettings {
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
// runs as a command behind the spinner. Until it ends, no key but ctrl+c
// does anything.
func (m model) startApply() (tea.Model, tea.Cmd) {
	m.applying = true

	return m, tea.Batch(m.spinner.Tick, m.applyCmd(m.changes()))
}

// applyCmd returns the command that calls ApplyChanges with changes, and
// force from the options.
func (m model) applyCmd(changes []phpini.Change) tea.Cmd {
	return func() tea.Msg {
		result, err := m.opts.Service.ApplyChanges(m.ctx, changes, phpini.ApplyOptions{Force: m.opts.Force})

		return applyMsg{result: result, err: err}
	}
}

// applied takes what the apply returned. A success, and a failed rename,
// which comes after the layers were written, read the layers again; the
// pending changes clear when that read ends. Any other error stops the
// apply with nothing written, and the pending changes stay.
func (m model) applied(msg applyMsg) (tea.Model, tea.Cmd) {
	if msg.err == nil {
		m.status = m.success(msg.result)

		return m.fit(), m.load()
	}

	m.status = m.failure(msg.err)

	if _, renamed := errors.AsType[*phpini.RenameError](msg.err); renamed {
		return m.fit(), m.load()
	}

	m.applying = false

	return m.fit(), nil
}

// success returns the status of an apply that ended: the versions whose
// php.ini it regenerated, or that none needed it.
func (m model) success(result phpini.ApplyResult) status {
	if len(result.Versions) == 0 {
		return status{text: m.text("screen.nothing_changed"), tone: toneGood}
	}

	minors := make([]string, 0, len(result.Versions))
	for _, version := range result.Versions {
		minors = append(minors, version.Version)
	}

	return status{text: m.text("screen.applied", strings.Join(minors, ", ")), tone: toneGood}
}

// failure returns the status of an error: its message and its hint, as the
// command line prints them, except that the hint of three errors is the
// one of the screen, where the command line says to run a command again.
func (m model) failure(err error) status {
	message, hint := console.New(console.Options{Translator: m.opts.Translator}).Describe(err, m.opts.Errors)
	if key := screenHint(err); key != "" {
		hint = m.text(key)
	}

	return status{text: message + ". " + hint + ".", tone: toneBad}
}

// screenHint returns the key of the hint that the screen gives err in
// place of the one of the command line, or an empty string when it gives
// none.
func screenHint(err error) string {
	if _, edited := errors.AsType[*phpini.EditedError](err); edited {
		return "screen.hint_edited"
	}

	if _, renamed := errors.AsType[*phpini.RenameError](err); renamed {
		return "screen.hint_not_renamed"
	}

	if _, locked := errors.AsType[*home.LockedError](err); locked {
		return "screen.hint_locked"
	}

	return ""
}
