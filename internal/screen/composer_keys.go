package screen

import (
	"context"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/window"
)

// composerKeys are the keys of the tab Composer. The list takes the ones that
// move and search.
type composerKeys struct {
	rows   key.Binding
	pages  key.Binding
	ends   key.Binding
	search key.Binding
	enter  key.Binding
	add    key.Binding
	update key.Binding
	remove key.Binding
}

// newComposerKeys returns the keys that the spec gives the tab.
func newComposerKeys() composerKeys {
	return composerKeys{
		rows:   key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑ ↓", "screen.key_rows")),
		pages:  key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdown", "screen.key_pages")),
		ends:   key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home end", "screen.key_ends")),
		search: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "screen.key_search")),
		enter:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "screen.key_composer_enter")),
		add:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "screen.key_composer_add")),
		update: key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "screen.key_composer_update")),
		remove: key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "screen.key_composer_remove")),
	}
}

// pressInComposer applies a key of the tab. The keys of the list work while a
// change runs, and the ones that start another do nothing.
func (m Model) pressInComposer(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if moved, took := m.composer.list.Press(msg); took {
		m.composer.list = moved

		return m, nil
	}

	switch {
	case m.working() || !m.composer.loaded:
		return m, nil
	case m.composer.status.Installed:
		return m.pressInInstalled(msg)
	case key.Matches(msg, m.composer.keys.enter):
		return m.changeComposer()
	}

	return m, nil
}

// pressInInstalled applies a key that changes what an installed Composer has.
func (m Model) pressInInstalled(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.composer.keys.add):
		return m.openAdd()
	case key.Matches(msg, m.composer.keys.update):
		return m.updateRow()
	case key.Matches(msg, m.composer.keys.remove):
		return m.removeRow()
	}

	return m, nil
}

// onUpdatable reports whether the cursor is on an installed Composer.
func (m Model) onUpdatable() bool {
	row, onRow := m.composer.list.Current()

	return onRow && row.ID == composerRow && m.composer.status.Installed
}

// updateComposer updates Composer, or says that it is up to date when both
// its release and the latest one are known and it is not behind.
func (m Model) updateComposer() (Model, tea.Cmd) {
	status := m.composer.status
	if status.Version != "" && status.Latest != "" && !status.Behind {
		current := console.Text{Key: "screen.composer_current", Args: []any{status.Version}}

		return m.tell(&window.Notice{Say: window.NoticeMsg{Kind: window.Done, Text: current}}), nil
	}

	return m.changeComposer()
}

// changeComposer installs Composer when it is missing, and updates it
// otherwise, as the change that runs.
func (m Model) changeComposer() (Model, tea.Cmd) {
	return m.start([]string{composerRow}, func(ctx context.Context, out *console.Console) error {
		return m.changer(out).Composer(ctx)
	})
}

// composerHints returns the keys of the tab for the footer.
func (m Model) composerHints() []window.Hint {
	switch {
	case m.composer.list.Typing():
		return []window.Hint{{Key: "enter", Word: m.text("screen.word_keep")}, {Key: "esc", Word: m.text("screen.word_clear")}}
	case !m.composer.loaded:
		return nil
	case !m.composer.status.Installed:
		return []window.Hint{{Key: "enter", Word: m.text("screen.word_install")}}
	}

	return []window.Hint{
		{Key: "a", Word: m.text("screen.word_add")},
		{Key: "u", Word: m.text("screen.word_update")},
		{Key: "x", Word: m.text("screen.word_remove")},
	}
}

// composerKeysList returns every key of the tab, for the list that ? opens.
func (m Model) composerKeysList() []window.Hint {
	k := m.composer.keys

	return m.look().HintsOf(k.rows, k.pages, k.ends, k.search, k.enter, k.add, k.update, k.remove)
}
