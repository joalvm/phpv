package screen

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/matrix"
	"github.com/joalvm/phpv/internal/versions"
)

// removableMsg is whether the version minor can be removed now: err says why
// when it cannot.
type removableMsg struct {
	minor string
	err   error
}

// removeMsg tells the screen that the user said yes to removing the version
// minor.
type removeMsg struct {
	minor string
}

// changer returns what runs the use cases of the versions for a change that
// prints on out.
func (m Model) changer(out *console.Console) versions.Changer {
	service := func() (*versions.Service, error) { return m.opts.Versions, nil }

	return versions.NewChanger(m.opts.Translator, out, service, m.opts.Errors)
}

// change does what Enter does on the row of the cursor: it activates an
// installed version, installs one that is not, repairs a damaged one as
// installing it does, and installs or updates Composer. The active version
// and a Composer that is up to date have nothing to change.
func (m Model) change() (Model, tea.Cmd) {
	if _, does := m.enterWord(); !does {
		return m, nil
	}

	version, onVersion := m.versions.current()

	switch {
	case !onVersion:
		return m.start([]string{composerRow}, func(ctx context.Context, out *console.Console) error {
			return m.changer(out).Composer(ctx)
		})
	case version.Installed && !version.Damaged:
		return m.start([]string{version.Minor}, func(ctx context.Context, out *console.Console) error {
			return m.changer(out).Activate(ctx, version.Minor)
		})
	}

	return m.start([]string{version.Minor}, func(ctx context.Context, out *console.Console) error {
		return m.changer(out).Add(ctx, version.Minor)
	})
}

// updateAll updates every version and Composer, as phpv update does. The rows
// that show the change are the ones that are behind, or every installed one
// when none is, since the command then has to look at each.
func (m Model) updateAll() (Model, tea.Cmd) {
	return m.start(m.updating(), func(ctx context.Context, out *console.Console) error {
		return m.changer(out).UpdateAll(ctx)
	})
}

// updating returns the rows that an update changes.
func (m Model) updating() []string {
	overview := m.versions.overview

	var behind, installed []string

	for _, version := range overview.Versions {
		if !version.Installed {
			continue
		}

		installed = append(installed, version.Minor)

		if version.Behind || version.Damaged {
			behind = append(behind, version.Minor)
		}
	}

	if overview.Composer.Behind {
		behind = append(behind, composerRow)
	}

	if len(behind) > 0 {
		return behind
	}

	if overview.Composer.Installed {
		installed = append(installed, composerRow)
	}

	return installed
}

// checkRemove asks the machine whether the version of the cursor can be removed,
// and not the list, which another terminal may have left behind: the active
// version cannot.
func (m Model) checkRemove() (Model, tea.Cmd) {
	version, onVersion := m.versions.current()
	if !onVersion || !version.Installed {
		return m, nil
	}

	return m, func() tea.Msg {
		return removableMsg{minor: version.Minor, err: m.opts.Versions.CheckRemovable(version.Minor)}
	}
}

// askRemove asks before it removes the version of msg, or says why it cannot be
// removed, as the command does. It asks nothing when another question or a
// change came first.
func (m Model) askRemove(msg removableMsg) Model {
	switch {
	case msg.err != nil:
		return m.tell(&notice{say: matrix.NoticeMsg{Err: msg.err}})
	case m.asking() || m.working():
		return m
	}

	remove := func() tea.Msg { return removeMsg{minor: msg.minor} }

	return m.ask(console.Text{Key: "screen.versions_remove_question", Args: []any{msg.minor}}, remove, nil)
}

// remove starts the removal of the version minor, as phpv uninstall does,
// unless another change runs or the version is no longer installed.
func (m Model) remove(minor string) (Model, tea.Cmd) {
	installed := slices.ContainsFunc(m.versions.overview.Versions, func(version versions.Version) bool {
		return version.Minor == minor && version.Installed
	})
	if m.working() || !installed {
		return m, nil
	}

	return m.start([]string{minor}, func(ctx context.Context, out *console.Console) error {
		return m.changer(out).Remove(ctx, minor)
	})
}
