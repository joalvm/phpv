package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/screen/matrix"
)

// The tabs have no common interface: each one is a field of Model, and these
// functions say, for the current tab, what each of them gives. A new tab adds
// its case to each.

// key returns the key of the name of the tab in screen.toml.
func (t Tab) key() string {
	switch t {
	case Versions:
		return "screen.tab_versions"
	case Extensions:
		return "screen.tab_extensions"
	case Settings:
		return "screen.tab_settings"
	case Composer:
		return "screen.tab_composer"
	case Diagnosis:
		return "screen.tab_diagnosis"
	}

	return ""
}

// next returns the tab after t, and the first one after the last.
func (t Tab) next() Tab {
	return (t + 1) % Tab(tabCount)
}

// previous returns the tab before t, and the last one before the first.
func (t Tab) previous() Tab {
	return (t + Tab(tabCount) - 1) % Tab(tabCount)
}

// face returns the tab of the matrix that t is, and false for any other tab.
func (t Tab) face() (matrix.Face, bool) {
	switch t {
	case Extensions:
		return matrix.Extensions, true
	case Settings:
		return matrix.Settings, true
	case Versions, Composer, Diagnosis:
		return 0, false
	}

	return 0, false
}

// show returns the screen on tab t. One that could not read what it shows reads
// again: the user may have just fixed what stopped it.
func (m Model) show(t Tab) Model {
	m.tab = t

	if face, ok := t.face(); ok {
		m.matrix = m.matrix.Show(face)
	}

	m.versions.stale = m.versions.stale || (t == Versions && m.versions.err != nil)
	m.composer.stale = m.composer.stale || (t == Composer && m.composer.failed)

	return m
}

// startMatrix starts the read that the matrix is due for, if it is.
func (m Model) startMatrix() (Model, tea.Cmd) {
	var cmd tea.Cmd

	m.matrix, cmd = m.matrix.Start()

	return m, cmd
}

// body returns the lines of the current tab.
func (m Model) body() []string {
	if _, ok := m.tab.face(); ok {
		return m.matrixBody()
	}

	switch m.tab {
	case Diagnosis:
		return m.diagnosisBody()
	case Versions:
		return m.versionsBody()
	case Composer:
		return m.composerBody()
	case Extensions, Settings:
		return nil
	}

	return nil
}

// hints returns the keys that the current tab shows in the footer.
func (m Model) hints() []matrix.Hint {
	if _, ok := m.tab.face(); ok {
		return m.matrix.Hints()
	}

	switch m.tab {
	case Diagnosis:
		return m.diagnosisHints()
	case Versions:
		return m.versionsHints()
	case Composer:
		return m.composerHints()
	case Extensions, Settings:
		return nil
	}

	return nil
}

// keysOfTab returns every key of the current tab, for the list that ? opens.
func (m Model) keysOfTab() []matrix.Hint {
	if _, ok := m.tab.face(); ok {
		return m.matrix.Keys()
	}

	switch m.tab {
	case Diagnosis:
		return m.diagnosisKeysList()
	case Versions:
		return m.versionsKeysList()
	case Composer:
		return m.composerKeysList()
	case Extensions, Settings:
		return nil
	}

	return nil
}

// pressInTab gives the current tab a key that the screen does not take. A key
// reaches the tab that is open and no other, so a key never changes what the
// user cannot see.
func (m Model) pressInTab(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if _, ok := m.tab.face(); ok {
		if m.working() && !m.matrix.Moves(msg) {
			return m, nil
		}

		return m.forward(msg)
	}

	switch m.tab {
	case Diagnosis:
		return m.pressInDiagnosis(msg), nil
	case Versions:
		return m.pressInVersions(msg)
	case Composer:
		return m.pressInComposer(msg)
	case Extensions, Settings:
		return m, nil
	}

	return m, nil
}

// typing reports whether the current tab takes every key, as a search or a
// cell that the user types in does.
func (m Model) typing() bool {
	if _, ok := m.tab.face(); ok {
		return m.matrix.Typing()
	}

	return m.tab == Composer && m.composer.list.Typing()
}

// typeInTab gives the key msg to the search or the cell that takes every key.
func (m Model) typeInTab(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if m.tab == Composer {
		return m.pressInComposer(msg)
	}

	return m.forward(msg)
}

// paste gives a paste to the search of the open tab, or to the matrix.
func (m Model) paste(msg tea.PasteMsg) (Model, tea.Cmd) {
	if m.tab == Composer {
		m.composer.list = m.composer.list.Paste(msg)

		return m, nil
	}

	return m.forward(msg)
}

// pending returns how many changes wait for ctrl+s, in every tab.
func (m Model) pending() int {
	return m.matrix.Pending()
}
