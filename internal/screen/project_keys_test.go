package screen

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

// inspected reads the project of m as the tab does, so a test says what the
// machine holds after a change and not only what the screen shows.
func inspected(t *testing.T, m machine) project.Report {
	t.Helper()

	report, err := m.options.Project.Inspect(t.Context(), project.Request{Dir: m.options.Dir, AllowNone: true})
	if err != nil {
		t.Fatalf("read the project: %v", err)
	}

	return report
}

// statesOf returns the state of each extension that report lists, by name.
func statesOf(report project.Report) map[string]project.State {
	states := make(map[string]project.State, len(report.Extensions))
	for _, extension := range report.Extensions {
		states[extension.Name] = extension.State
	}

	return states
}

func TestProject_SpaceMarksAndUnmarksTheRowAndAMarksThemAll(t *testing.T) {
	t.Parallel()

	open := projectOpen(t, newMachine(t, spanish, projectScene()), 80, 24)

	if got, want := open.project.box.Marked(), []int{0, 1}; !slices.Equal(got, want) {
		t.Fatalf("Marked() on opening = %v, want every pending extension, %v", got, want)
	}

	tests := []struct {
		name string
		keys []string
		want []int
	}{
		{name: "space_unmarks_the_row_of_the_cursor", keys: []string{"space"}, want: []int{1}},
		{name: "space_again_marks_it", keys: []string{"space", "space"}, want: []int{0, 1}},
		{name: "space_on_the_next_row", keys: []string{"down", "space"}, want: []int{0}},
		{name: "space_on_a_row_that_is_already_on_marks_nothing", keys: []string{"down", "down", "space"}, want: []int{0, 1}},
		{name: "a_marks_them_all_after_unmarking", keys: []string{"space", "a"}, want: []int{0, 1}},
		{name: "a_when_all_are_marked_unmarks_them", keys: []string{"a"}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := pressed(t, open, tt.keys...).project.box.Marked(); !slices.Equal(got, tt.want) {
				t.Errorf("Marked() after %v = %v, want %v", tt.keys, got, tt.want)
			}
		})
	}
}

func TestProject_EnterTurnsOnTheMarkedExtensionsAndNoOtherOne(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	d := driven(t, projectOpen(t, m, 80, 24), nil)

	d.press("space", "enter")

	got := d.afterProject()

	states := statesOf(inspected(t, m))
	if states["intl"] != project.Active || states["gd"] != project.Pending {
		t.Errorf("after Enter with gd unmarked, intl is %q and gd %q, want %q and %q", states["intl"], states["gd"], project.Active, project.Pending)
	}

	mustSay(t, got, "intl: activa en la configuración global.", "● intl", "□ gd", "espacio marca")
}

func TestProject_EnterWithNothingMarkedStartsNothing(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	open := pressed(t, projectOpen(t, m, 80, 24), "a")

	got, cmd := open.step(press("enter"))

	if got.working() || cmd != nil {
		t.Errorf("Enter with nothing marked started a change (working = %v, command = %v), want nothing", got.working(), cmd != nil)
	}

	if states := statesOf(inspected(t, m)); states["gd"] != project.Pending || states["intl"] != project.Pending {
		t.Errorf("states after Enter with nothing marked = %v, want gd and intl still pending", states)
	}
}

func TestProject_AnExtensionThatPHPCannotLoadIsNamedAndTheOthersStayOn(t *testing.T) {
	t.Parallel()

	s := projectScene()
	s.cannotLoad = []string{"gd"}
	m := newMachine(t, spanish, s)
	d := driven(t, projectOpen(t, m, 80, 24), nil)

	d.press("enter")

	got := d.afterProject()

	mustSay(t, got, "gd", "ERROR")

	if states := statesOf(inspected(t, m)); states["intl"] != project.Active {
		t.Errorf("intl after Enter = %q, want %q: only gd fails to load", states["intl"], project.Active)
	}
}

// TestProject_AMessageKeepsItsDistanceFromTheBox turns extensions on in a terminal
// where the box takes every row that the message leaves.
func TestProject_AMessageKeepsItsDistanceFromTheBox(t *testing.T) {
	t.Parallel()

	d := driven(t, projectOpen(t, newMachine(t, spanish, projectScene()), 80, 20), nil)

	d.press("enter")

	lines := shown(d.afterProject())
	said := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "activas en la configuración global.") })

	if said < 2 || lines[said-1] != "" || !strings.Contains(lines[said-2], "┘") {
		t.Errorf("the message is not one empty line under the box:\n%s", strings.Join(lines, "\n"))
	}
}

func TestProject_EscGoesBackToTheExtensionsAsTheUserLeftThem(t *testing.T) {
	t.Parallel()

	open := projectOpen(t, newMachine(t, spanish, projectScene()), 80, 24)
	left := pressed(t, open, "space", "down", "v", "up", "esc")

	if left.project.choosing {
		t.Error("esc left the choice of PHP open, want the extensions")
	}

	if got, want := left.project.box.Marked(), []int{1}; !slices.Equal(got, want) {
		t.Errorf("Marked() after the round trip = %v, want %v: gd stays unmarked", got, want)
	}

	if got, want := left.project.box.Cursor(), 1; got != want {
		t.Errorf("Cursor() after the round trip = %d, want %d", got, want)
	}
}

func TestProject_EscLeavesTheWaitForThePublishedVersions(t *testing.T) {
	t.Parallel()

	open := projectOpen(t, newMachine(t, spanish, projectScene()), 80, 24)

	waiting, cmd := open.step(press("v"))
	mustSay(t, waiting, "Leyendo las versiones publicadas de PHP", "esc vuelve")

	if strings.Contains(on(waiting), "espacio marca") {
		t.Errorf("the footer names a key that does nothing while the versions are read:\n%s", on(waiting))
	}

	back, _ := waiting.step(press("esc"))

	if got := settled(t, back, cmd); got.project.choosing || got.project.offering || asking(got) {
		t.Errorf("the choice of PHP opened after esc:\n%s", on(got))
	}
}

// TestProject_VWhileTheProjectIsReadAgainLosesNoRead presses v before the read
// that follows a change has ended: the tab must still take what that read found.
func TestProject_VWhileTheProjectIsReadAgainLosesNoRead(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	open := projectOpen(t, m, 80, 24)

	turnOn(t, m.options.Service, []string{"gd"})

	reading, read := open.step(matrix.ChangedMsg{})
	pressing, cmd := reading.step(press("v"))

	got := settled(t, settled(t, pressing, cmd), read)
	if got.project.reading || got.project.choosing {
		t.Errorf("reading = %v and choosing = %v after the read ended, want the extensions", got.project.reading, got.project.choosing)
	}

	mustSay(t, got, "● gd")
}

func TestProject_ThePHPThatTheUserChoosesIsInstalledAndItsExtensionsAreShown(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	d := driven(t, projectOpen(t, m, 80, 24), nil)

	d.press("v")
	d.until(func(m Model) bool { return m.project.choosing })
	d.press("enter")

	got := d.afterProject()

	if _, active := installedOf(t, m); active != "8.3" {
		t.Errorf("the active PHP after the choice = %q, want 8.3", active)
	}

	if got.project.choosing {
		t.Error("the choice of PHP is still open after the change, want the extensions of the new PHP")
	}

	mustSay(t, got, "PHP activo", "8.3.37", "Extensiones del proyecto")
}

func TestProject_EnterOnTheActivePHPGoesOnWithoutAChange(t *testing.T) {
	t.Parallel()

	open := pressed(t, projectOpen(t, newMachine(t, spanish, projectScene()), 80, 24), "v", "up", "up")

	got, cmd := open.step(press("enter"))

	if got.working() || cmd != nil || got.project.choosing {
		t.Errorf("Enter on the active PHP: working = %v, command = %v, choosing = %v, want the extensions and no change", got.working(), cmd != nil, got.project.choosing)
	}
}

func TestProject_TheChoiceOfPHPOpensByItselfTheFirstTimeAndOnlyThen(t *testing.T) {
	t.Parallel()

	d := driven(t, projectOpen(t, newMachine(t, spanish, refusedScene()), 80, 24), nil)

	if !d.m.project.choosing {
		t.Fatalf("the choice of PHP did not open for a PHP that the project does not admit:\n%s", on(d.m))
	}

	d.press("esc")

	d.give(matrix.ChangedMsg{})

	got := d.until(func(m Model) bool { return m.project.loaded && !m.project.reading && !m.project.stale })

	if got.project.choosing {
		t.Errorf("the choice of PHP opened again at the second read:\n%s", on(got))
	}
}

func TestProject_AChangeInVersionsIsReadWhenTheTabComesBack(t *testing.T) {
	t.Parallel()

	d := driven(t, pressed(t, projectOpen(t, newMachine(t, spanish, projectScene()), 80, 24), "2", "down", "down"), nil)

	d.press("enter")
	d.finish()
	d.press("1")

	got := d.until(func(m Model) bool { return m.project.loaded && !m.project.reading && !m.project.stale })

	mustSay(t, got, "PHP activo", "8.4.28")
}

func TestProject_WhileAChangeRunsOnlyTheCursorMoves(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	started, _ := pressed(t, projectOpen(t, m, 80, 24), "v").step(press("enter"))

	if !started.working() {
		t.Fatalf("the choice of PHP started no change:\n%s", on(started))
	}

	moved := pressed(t, started, "up")
	if got, want := moved.project.phpBox.Cursor(), started.project.phpBox.Cursor()-1; got != want {
		t.Errorf("Cursor() after up while a change runs = %d, want %d", got, want)
	}

	for _, keys := range [][]string{{"enter"}, {"esc"}, {"v"}, {"space"}, {"a"}} {
		got, cmd := started.step(press(keys[0]))

		if !got.project.choosing || cmd != nil && got.work.job != started.work.job {
			t.Errorf("%v while a change runs changed the screen (choosing = %v), want nothing", keys, got.project.choosing)
		}
	}
}

func TestProject_ABrokenComposerJSONLeavesTheTabsWorking(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	withBrokenProject(t, &m)

	got := pressed(t, projectOpen(t, m, 80, 24), "space", "enter", "v", "tab")

	if got.tab != Versions {
		t.Errorf("tab after a project that cannot be read = %v, want %v", got.tab, Versions)
	}
}

// give hands the screen a message as the program does, and runs what it starts.
func (d *driver) give(msg tea.Msg) {
	d.t.Helper()

	next, cmd := d.m.step(msg)
	d.m = next

	d.run(cmd)
}

func TestProject_ReadsTheProjectOnlyWhenItsTabOpens(t *testing.T) {
	t.Parallel()

	open := newMachine(t, spanish, projectScene()).opened(t, 80, 24)

	if open.project.started {
		t.Fatal("the tab Project read the project while another tab was open, want nothing until it opens")
	}

	if got := pressed(t, open, "1"); !got.project.loaded {
		t.Errorf("the tab Project has not read the project once it opened:\n%s", on(got))
	}
}
