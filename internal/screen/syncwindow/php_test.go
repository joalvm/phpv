package syncwindow

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// ends reports whether the command that the key called name starts ends the
// program.
func ends(m Model, name string) bool {
	_, cmd := m.Update(keyOf(name))
	if cmd == nil {
		return false
	}

	_, quits := cmd().(tea.QuitMsg)

	return quits
}

// mustShow fails when m does not show every one of want.
func mustShow(t *testing.T, m Model, want ...string) {
	t.Helper()

	got := shown(m)
	for _, text := range want {
		if !strings.Contains(got, text) {
			t.Errorf("the window has no %q:\n%s", text, got)
		}
	}
}

func TestModel_VOpensTheBoxOfPHPAndEscGoesBack(t *testing.T) {
	t.Parallel()

	m := open(t, tienda(t), plain())
	box := press(m, "v")

	mustShow(t, box, "Which PHP do you use in this project?", "PHP 8.6", "install and use PHP 8.3", "esc back")

	if strings.Contains(shown(box), "1 Extensions") {
		t.Errorf("the box of PHP keeps the tabs:\n%s", shown(box))
	}

	mustShow(t, press(box, "up"), "use PHP 8.4")
	mustShow(t, press(box, "up", "up"), "go on with PHP 8.5")
	mustShow(t, press(box, "?"), "close the box without changing PHP", "install or update it")

	for _, closed := range []Model{press(box, "esc"), press(box, "up", "up", "enter")} {
		if !strings.Contains(shown(closed), "1 Extensions") {
			t.Errorf("esc or enter on the active PHP does not go back to the tabs:\n%s", shown(closed))
		}
	}

	if !ends(box, "q") {
		t.Error("q in the box does not end the window")
	}
}

func TestModel_TheBoxThatOpensByItselfGoesOnWithTheActivePHP(t *testing.T) {
	t.Parallel()

	m := open(t, legacy(), plain())

	mustShow(t, m, "PHP 8.5 is newer than the project admits.", "go on with PHP 8.5")

	on := press(m, "esc")
	mustShow(t, on, "1 Extensions", "DOES NOT MEET")

	if ends(m, "esc") {
		t.Error("esc ends the window with an active PHP")
	}
}

func TestModel_WithoutAnActivePHPEscLeaves(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	m.bare, m.on, m.dlls = true, nil, nil
	box := open(t, m, plain())

	mustShow(t, box, "NONE", "esc leave", "use PHP 8.4")

	if !ends(box, "esc") {
		t.Error("esc without an active PHP does not leave")
	}
}

func TestModel_WithoutAnyVersionTheWindowEnds(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	m.bare, m.on, m.dlls, m.stand.installed, m.stand.server = true, nil, nil, nil, unreachable
	s := m.build(t)
	window := unread(t, s, plain())

	next, cmd := window.Update(window.readReleases()())

	after, _ := next.(Model)
	if _, quits := cmd().(tea.QuitMsg); !quits {
		t.Errorf("with no version the window stays:\n%s", shown(after))
	}

	if after.failed == nil {
		t.Error("the window keeps no error for its command")
	}
}
