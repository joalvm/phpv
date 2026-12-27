package config

import (
	"errors"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/screen/config/configtest"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// stateModel returns the tabs with one extension, called ext, with the state
// of each version in their order.
func stateModel(t *testing.T, states ...phpini.LoadState) Model {
	t.Helper()

	list := phpini.LoadedExtensions{Versions: configtest.Versions(), Extensions: []phpini.LoadedRow{
		configtest.Extension("ext", configtest.Versions(), states...),
	}}

	return read(t, newModel(t, i18n.English), list, phpini.SettingList{Versions: configtest.Versions()})
}

// spaceCase is what space does to an extension: its state in each version,
// the keys that choose the scope, and the row after space. One that takes no
// change has refused, and what space says.
type spaceCase struct {
	name    string
	states  []phpini.LoadState
	scope   []string
	want    string
	refused string
}

func TestPending_SpaceAsksForTheOtherStateAndAgainDropsIt(t *testing.T) {
	t.Parallel()

	const (
		builtIn = phpini.LoadBuiltIn
		active  = phpini.LoadActive
		off     = phpini.LoadOff
		absent  = phpini.LoadAbsent
		broken  = phpini.LoadNotLoaded
		missing = phpini.LoadMissing
	)

	tests := []spaceCase{
		{name: "off", states: []phpini.LoadState{off, off}, want: "■ ext turns on not saved"},
		{name: "active", states: []phpini.LoadState{active, active}, want: "□ ext turns off not saved"},
		{name: "does_not_load", states: []phpini.LoadState{broken, broken}, want: "□ ext turns off not saved"},
		{
			name: "missing", states: []phpini.LoadState{missing, missing},
			want: "□ ext turns off not saved, does not exist in PHP 8.5 and 8.4",
		},
		{name: "off_in_one", states: []phpini.LoadState{off, off}, scope: []string{"right"}, want: "■ ext turns on not saved"},
		{
			name: "active_in_one", states: []phpini.LoadState{active, off},
			scope: []string{"right"}, want: "□ ext turns off not saved",
		},
		{name: "missing_in_one", states: []phpini.LoadState{missing, off}, scope: []string{"right"}, want: "□ ext turns off not saved"},
		{name: "built_in", states: []phpini.LoadState{builtIn, builtIn}, refused: "ext is built into PHP: it cannot be turned off."},
		{
			name: "built_in_in_one", states: []phpini.LoadState{off, builtIn}, scope: []string{"right", "right"},
			refused: "ext is built into PHP: it cannot be turned off.",
		},
		{
			name: "absent_in_one", states: []phpini.LoadState{absent, off}, scope: []string{"right"},
			refused: "ext does not exist in PHP 8.4.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := press(stateModel(t, tc.states...), tc.scope...)
			if tc.refused != "" {
				checkRefused(t, m, tc.refused)

				return
			}

			checkAskedAndDropped(t, m, tc.want)
		})
	}
}

// checkRefused fails when space changes the row of ext, or does not say want.
func checkRefused(t *testing.T, m Model, want string) {
	t.Helper()

	before, marked := rowOf(m, "ext"), press(m, "space")

	if got := told(t, m, "space"); got != want || rowOf(marked, "ext") != before || marked.Pending() != 0 {
		t.Errorf("space says %q and the row is %q, want %q and %q", got, rowOf(marked, "ext"), want, before)
	}
}

// checkAskedAndDropped fails when space does not leave want as the row of ext,
// or a second one does not put it back.
func checkAskedAndDropped(t *testing.T, m Model, want string) {
	t.Helper()

	before, marked := rowOf(m, "ext"), press(m, "space")

	if got := rowOf(marked, "ext"); got != want || marked.Pending() != 1 {
		t.Errorf("after space the row is %q with %d changes, want %q", got, marked.Pending(), want)
	}

	if again := press(marked, "space"); rowOf(again, "ext") != before || again.Pending() != 0 {
		t.Errorf("after two the row is %q, want %q", rowOf(again, "ext"), before)
	}
}

func TestPending_DeleteRemovesWhatTheUserSet(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.SQLExtensions(), configtest.LimitSettings()).Show(Settings)
	m = press(m, "/", "limit", "enter")

	all := press(m, "delete")
	if got, want := rowOf(all, "memory_limit"), "memory_limit removed not saved, 512M in PHP 8.5"; got != want {
		t.Errorf("delete in every version gives %q, want %q", got, want)
	}

	if got, want := rowOf(press(all, "right"), "memory_limit"), "memory_limit removed not saved"; got != want {
		t.Errorf("8.4 shows %q, want %q", got, want)
	}

	if again := press(all, "delete"); again.Pending() != 1 {
		t.Errorf("delete again keeps %d changes, want the removal", again.Pending())
	}

	// Keeping the value that the editor opens with undoes the removal.
	if kept := press(all, "enter", "enter"); kept.Pending() != 0 {
		t.Errorf("keeping the stored value leaves %d changes", kept.Pending())
	}

	if set := press(m, "down", "delete"); set.Pending() != 0 {
		t.Error("delete on what PHP says makes a change")
	}

	edited := press(m, "down", "enter", "backspace", "9", "enter", "delete")
	if edited.Pending() != 0 || rowOf(edited, "max_memory_limit") != rowOf(m, "max_memory_limit") {
		t.Errorf("delete on an edit leaves %q", rowOf(edited, "max_memory_limit"))
	}

	if old := press(m, "right", "right", "delete"); rowOf(old, "memory_limit") != "■ memory_limit removed not saved" {
		t.Errorf("delete in 8.5 gives %q", rowOf(old, "memory_limit"))
	}
}

func TestPending_EscClosesTheSearchThenDropsEveryChange(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.SQLExtensions(), configtest.LimitSettings())
	m = press(m, "space", "/", "sql", "enter", "down", "down", "space")
	settings := press(m.Show(Settings), "/", "limit", "enter", "delete")

	if got, want := hints(settings), "enter edit  delete remove  ctrl+s save 3  ←→ scope"; got != want {
		t.Errorf("the footer is %q, want %q", got, want)
	}

	// Each esc closes the search of its tab before it drops a change.
	searched := press(press(settings, "esc").Show(Extensions), "esc")
	if view := strings.Join(shown(searched), "\n"); searched.Pending() != 3 || strings.Contains(view, "esc clear") {
		t.Errorf("after closing both searches %d changes wait:\n%s", searched.Pending(), view)
	}

	dropped := press(searched, "esc")
	if dropped.Pending() != 0 || hints(dropped) != "space mark  ←→ scope  ctrl+s save" {
		t.Errorf("the last esc leaves %d changes and %q", dropped.Pending(), hints(dropped))
	}
}

func TestPending_AReadDropsTheChangesAlreadySavedAndOfRemovedVersions(t *testing.T) {
	t.Parallel()

	list := configtest.SQLExtensions()
	m := read(t, newModel(t, i18n.English), list, configtest.LimitSettings())
	// mysqli and pdo_pgsql in every version, and pdo_mysql in each one.
	m = press(m, "space", "down", "down", "down", "space", "right", "up", "space", "right", "space")

	if m.Pending() != 4 {
		t.Fatalf("%d changes wait, want 4", m.Pending())
	}

	on := true
	saved := configtest.SQLExtensions()
	saved.Extensions[0].Global = &on
	saved.Extensions[0].States["8.4"], saved.Extensions[0].States["8.5"] = phpini.LoadActive, phpini.LoadActive
	saved.Extensions[2].States["8.5"], saved.Extensions[2].SetBy["8.5"] = phpini.LoadActive, phpini.SettingFromVersion

	if got := read(t, m, saved, configtest.LimitSettings()).Pending(); got != 2 {
		t.Errorf("after a read with two changes saved, %d wait, want 2: pdo_pgsql and 8.4", got)
	}

	gone := configtest.SQLExtensions()
	gone.Versions = []string{"8.5"}

	if got := read(t, m, gone, configtest.LimitSettings()).Pending(); got != 3 {
		t.Errorf("after 8.4 went, %d wait, want 3", got)
	}

	failed, _ := m.Update(LoadedMsg{Err: errors.New("busy")})
	if failed.Pending() != 4 {
		t.Errorf("a failed read drops %d changes", 4-failed.Pending())
	}
}

// ownSettings returns what phpini reads once the user set, for 8.5 alone,
// display_errors as On, which PHP gives back as 1, and xdebug.mode, which no
// PHP knows.
func ownSettings() phpini.SettingList {
	on := configtest.Setting("display_errors", configtest.Versions(), new(""), new("1"))
	on.SetBy["8.5"], on.Layers["8.5"] = phpini.SettingFromVersion, new("On")

	unknown := configtest.Setting("xdebug.mode", configtest.Versions(), nil, nil)
	unknown.SetBy["8.5"], unknown.Layers["8.5"] = phpini.SettingFromVersion, new("debug")

	return phpini.SettingList{Versions: configtest.Versions(), Settings: []phpini.SettingValues{on, unknown}}
}

func TestPending_AValueThatPHPGivesBackInAnotherWayIsSaved(t *testing.T) {
	t.Parallel()

	before := ownSettings()
	before.Settings[0] = configtest.Setting("display_errors", configtest.Versions(), new(""), new(""))

	m := read(t, newModel(t, i18n.English), configtest.SQLExtensions(), before).Show(Settings)
	m = press(m, "right", "right", "/", "display", "enter", "enter", "backspace", "backspace", "On", "enter")

	saved := read(t, m, configtest.SQLExtensions(), ownSettings())
	if got := saved.Pending(); got != 0 {
		t.Errorf("after On is saved %d changes wait", got)
	}

	// The editor opens with what the user wrote, not with what PHP gives.
	if got := rowOf(press(saved, "enter"), "display_errors"); !strings.HasPrefix(got, "■ display_errors On_") {
		t.Errorf("the editor shows %q, want On", got)
	}
}

func TestPending_DeleteRemovesADirectiveThatThePHPDoesNotKnow(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.SQLExtensions(), ownSettings()).Show(Settings)
	removed := press(m, "right", "right", "/", "xdebug", "enter", "delete")

	if got, want := rowOf(removed, "xdebug.mode"), "xdebug.mode removed not saved"; got != want || removed.Pending() != 1 {
		t.Errorf("delete gives %q with %d changes, want %q", got, removed.Pending(), want)
	}

	after := ownSettings()
	after.Settings[1] = configtest.Setting("xdebug.mode", configtest.Versions(), nil, nil)

	if got := read(t, removed, configtest.SQLExtensions(), after).Pending(); got != 0 {
		t.Errorf("after the removal is saved %d changes wait", got)
	}
}

func TestPending_ChangedTellsWhatTheUserAskedFromWhatAProjectProposes(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.SQLExtensions(), configtest.LimitSettings())
	if m.Changed() {
		t.Error("tabs that nobody touched are changed")
	}

	asked := press(m, "space")
	if !asked.Changed() {
		t.Error("a marked extension is no change")
	}

	if press(asked, "space").Changed() {
		t.Error("a mark taken back is still a change")
	}
}
