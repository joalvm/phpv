package screen

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/window"
)

// packagePrefix is what the id of the row of a global package starts with.
const packagePrefix = "package "

// currentPackage returns the global package of the row of the cursor.
func (m Model) currentPackage() (composer.GlobalPackage, bool) {
	row, onRow := m.composer.list.Current()
	name, isPackage := strings.CutPrefix(row.ID, packagePrefix)
	i := slices.IndexFunc(m.composer.packages, func(p composer.GlobalPackage) bool { return p.Name == name })

	if !onRow || !isPackage || i < 0 {
		return composer.GlobalPackage{}, false
	}

	return m.composer.packages[i], true
}

// updateRow does what u does: it updates the global package of the row of the
// cursor, or Composer on its row.
func (m Model) updateRow() (Model, tea.Cmd) {
	if global, onPackage := m.currentPackage(); onPackage {
		return m.updatePackage(global)
	}

	if m.onUpdatable() {
		return m.updateComposer()
	}

	return m, nil
}

// removeRow does what x does: it asks before it removes the global package of
// the row of the cursor, or Composer with its packages on its row.
func (m Model) removeRow() (Model, tea.Cmd) {
	if global, onPackage := m.currentPackage(); onPackage {
		return m.askRemovePackage(global), nil
	}

	if m.onUpdatable() {
		return m.askRemoveComposer(), nil
	}

	return m, nil
}

// updatePackage updates global, or says that it is up to date. A version that
// composer.json does not ask for is asked about first. Without what Composer
// says of the package, composer global update takes it as far as it can.
func (m Model) updatePackage(global composer.GlobalPackage) (Model, tea.Cmd) {
	state, told := m.composer.states.found[global.Name]

	switch {
	case !told:
		return m.startUpdate(composer.GlobalState{Name: global.Name})
	case !state.Behind:
		current := console.Text{Key: "screen.composer_package_current", Args: []any{global.Name, global.Version}}

		return m.tell(&window.Notice{Say: window.NoticeMsg{Kind: window.Done, Text: current}}), nil
	case !state.Allowed:
		args := []any{global.Name, global.Version, state.Latest, state.Asked}
		text := console.Text{Key: "screen.composer_update_question", Args: args}
		yes := confirmed(func(m Model) (Model, tea.Cmd) { return m.startUpdate(state) })

		return m.ask(text, yes, nil), nil
	}

	return m.startUpdate(state)
}

// startUpdate takes the global package of state to a new version, and says
// which one it got, or that it kept the one it had.
func (m Model) startUpdate(state composer.GlobalState) (Model, tea.Cmd) {
	work := newComposerWork(state.Name, "screen.composer_state_updating", "screen.composer_updating")

	return m.startComposerWork(work, func(ctx context.Context, out *console.Console, say func(string)) error {
		from, to, err := m.opts.Composer.UpdateGlobal(ctx, state, say)

		switch {
		case err != nil:
			return err
		case from == to:
			return out.Warning("screen.composer_update_kept", state.Name, from, m.header.active)
		}

		return out.Done("screen.composer_updated", state.Name, from, to)
	})
}

// askRemovePackage asks before it removes global, and names its commands.
func (m Model) askRemovePackage(global composer.GlobalPackage) Model {
	text := console.Text{Key: "screen.composer_remove_package_question", Args: []any{global.Name}}

	if count := len(global.Commands); count > 0 {
		text.Key = m.opts.Translator.Plural(text.Key, count)
		text.Args = append(text.Args, strings.Join(global.Commands, ", "))
	}

	yes := confirmed(func(m Model) (Model, tea.Cmd) {
		work := newComposerWork(global.Name, "screen.composer_state_removing", "screen.composer_removing")

		return m.startComposerWork(work, func(ctx context.Context, out *console.Console, say func(string)) error {
			if err := m.opts.Composer.RemoveGlobal(ctx, global.Name, say); err != nil {
				return err
			}

			return out.Done("screen.composer_package_removed", global.Name)
		})
	})

	return m.ask(text, yes, nil)
}

// askRemoveComposer asks before it removes Composer, and says how many global
// packages go with it.
func (m Model) askRemoveComposer() Model {
	text := console.Text{Key: "screen.composer_remove_question"}

	if count := len(m.composer.packages); count > 0 {
		text.Key, text.Args = m.opts.Translator.Plural(text.Key, count), []any{count}
	}

	return m.ask(text, confirmed(Model.removeComposer), nil)
}

// removeComposer removes Composer as phpv uninstall composer does.
func (m Model) removeComposer() (Model, tea.Cmd) {
	m, cmd := m.start([]string{composerRow}, func(ctx context.Context, out *console.Console) error {
		return m.changer(out).RemoveComposer(ctx)
	})
	m.work.composer = &composerWork{row: composerRow, state: "screen.composer_state_removing"}

	return m, cmd
}

// confirmed returns what a yes sends to run start on the screen, unless a
// change came first.
func confirmed(start func(m Model) (Model, tea.Cmd)) tea.Cmd {
	return func() tea.Msg {
		return againMsg(func(m Model) (Model, tea.Cmd) {
			if m.working() {
				return m, nil
			}

			return start(m)
		})
	}
}
