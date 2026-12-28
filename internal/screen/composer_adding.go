package screen

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
)

// addChosen closes the box on the result of its cursor: it adds that package,
// or takes the cursor to its row when it is a global one already.
func (m Model) addChosen() (Model, tea.Cmd) {
	chosen, onResult := m.composer.add.list.Current()
	if !onResult {
		return m, nil
	}

	back := m.composer.add.from
	m = m.closeAdd()

	if i := slices.IndexFunc(m.composer.packages, sameName(chosen.ID)); i >= 0 {
		m.composer.list = m.composer.list.Select(packagePrefix + m.composer.packages[i].Name)

		return m, nil
	}

	return m.startAdd(chosen.ID, back)
}

// startAdd adds the global package name, whose row shows meanwhile with the
// cursor on it. The cursor goes back to the row back if Composer cannot add it.
func (m Model) startAdd(name, back string) (Model, tea.Cmd) {
	work := newComposerWork(name, "screen.composer_state_adding", "screen.composer_adding")
	work.adds, work.back = true, back

	m, cmd := m.startComposerWork(work, func(ctx context.Context, out *console.Console, say func(string)) error {
		version, commands, err := m.opts.Composer.AddGlobal(ctx, name, say)
		if err != nil {
			return err
		}

		work.version, work.commands = version, commands

		err = out.Done("screen.composer_added", name, version)
		if count := len(commands); err == nil && count > 0 {
			key := m.opts.Translator.Plural("screen.composer_line_commands", count)
			err = out.Aside(key, strings.Join(commands, ", "))
		}

		return err
	})

	m.composer.list = m.composer.list.SetContent(m.composerContent()).Select(work.row)

	return m, cmd
}

// addEnded leaves the list as the end of work, which failed with err, leaves
// it until the tab reads again: with the package that was added, or without
// its row and with the cursor where it was.
func (m Model) addEnded(work *composerWork, err error) Model {
	switch {
	case work == nil || !work.adds:
		return m
	case err != nil:
		m.composer.list = m.composer.list.Select(work.back)
	default:
		added := composer.GlobalPackage{Name: work.name, Version: work.version, Commands: work.commands, Installed: true}
		m.composer.packages = append(slices.Clone(m.composer.packages), added)
	}

	return m
}
