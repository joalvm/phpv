package screen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/platform"
)

// installedOf returns the minor versions that the phpv folder of m holds, and
// the active one.
func installedOf(t *testing.T, m machine) (installed []string, active string) {
	t.Helper()

	installed, err := m.versionsHome.Installed()
	if err != nil {
		t.Fatalf("read the installed versions: %v", err)
	}

	active, err = m.versionsHome.Active()
	if err != nil {
		t.Fatalf("read the active version: %v", err)
	}

	return installed, active
}

// changed opens the tab Versions of m, presses keys, answers each question that
// the change asks with the next of answers, and returns the screen once the
// change ended and the tab read again.
func changed(t *testing.T, m machine, keys []string, answers ...string) Model {
	t.Helper()

	d := driven(t, versionsOpen(t, m, 80, 24), nil)
	d.press(keys...)

	for _, answer := range answers {
		d.until(asking)
		d.press(answer)
	}

	return d.finish()
}

// mustSay fails unless the screen m shows every one of words.
func mustSay(t *testing.T, m Model, words ...string) {
	t.Helper()

	for _, word := range words {
		if !strings.Contains(on(m), word) {
			t.Errorf("the screen does not say %q:\n%s", word, on(m))
		}
	}
}

func TestVersions_EnterInstallsTheVersionThatIsNotInstalled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		answer     string
		wantActive string
		wantHeader string
	}{
		{name: "and_a_yes_makes_it_the_active_one", answer: "s", wantActive: "8.6", wantHeader: "PHP activo 8.6.0"},
		{name: "and_a_no_leaves_the_active_one_as_it_was", answer: "n", wantActive: "8.5", wantHeader: "PHP activo 8.5.13"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, spanish, approvedScene())
			after := changed(t, m, []string{"enter"}, tt.answer)

			installed, active := installedOf(t, m)
			if !slices.Contains(installed, "8.6") || active != tt.wantActive {
				t.Errorf("installed = %v and active = %q, want 8.6 installed and %s active", installed, active, tt.wantActive)
			}

			mustSay(t, after, tt.wantHeader, "● 8.6", "LISTO")
		})
	}
}

func TestVersions_EnterActivatesTheVersionThatIsInstalled(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	after := changed(t, m, []string{"down", "down", "enter"})

	if _, active := installedOf(t, m); active != "8.4" {
		t.Errorf("active = %q, want 8.4", active)
	}

	mustSay(t, after, "PHP activo 8.4.28")
}

func TestVersions_EnterOnTheActiveVersionDoesNothing(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	open := versionsOpen(t, m, 80, 24)

	next, cmd := pressedStep(open, "down", "enter")
	if next.working() || cmd != nil || next.notice != nil {
		t.Errorf("working = %v, command = %v and notice = %v after Enter on the active version, want none", next.working(), cmd != nil, next.notice)
	}
}

// pressedStep gives m the keys and returns the model and the command of the
// last one, without running a command.
func pressedStep(m Model, keys ...string) (Model, tea.Cmd) {
	var cmd tea.Cmd

	for _, name := range keys {
		m, cmd = m.step(press(name))
	}

	return m, cmd
}

func TestVersions_XOnTheActiveVersionSaysWhyItStays(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	after := pressed(t, versionsOpen(t, m, 80, 24), "down", "x")

	installed, active := installedOf(t, m)
	if !slices.Contains(installed, "8.5") || active != "8.5" {
		t.Errorf("installed = %v and active = %q, want 8.5 installed and active", installed, active)
	}

	mustSay(t, after, "ERROR", "PHP 8.5 es la versión activa.", "● 8.5")
}

func TestVersions_XRemovesAnotherVersionAfterAYes(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	d := driven(t, versionsOpen(t, m, 80, 24), nil)

	d.press("down", "down", "x")
	asked := d.until(asking)
	mustSay(t, asked, "¿Eliminar PHP 8.4? Sus ajustes se conservan.")

	d.press("s")
	after := d.finish()

	if installed, _ := installedOf(t, m); slices.Contains(installed, "8.4") {
		t.Errorf("installed = %v, want 8.4 gone", installed)
	}

	mustSay(t, after, "○ 8.4")
}

func TestVersions_XKeepsTheVersionAfterANoAndAfterEsc(t *testing.T) {
	t.Parallel()

	for _, answer := range []string{"n", "esc"} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, spanish, approvedScene())
			open := versionsOpen(t, m, 80, 24)

			asked, _ := pressedStep(open, "down", "down", "x")
			next, cmd := asked.step(press(answer))

			if next.working() || cmd != nil || next.notice != nil {
				t.Errorf("working = %v, command = %v and notice = %v after %q, want none", next.working(), cmd != nil, next.notice, answer)
			}

			if installed, _ := installedOf(t, m); !slices.Contains(installed, "8.4") {
				t.Errorf("installed = %v, want 8.4 kept", installed)
			}
		})
	}
}

func TestVersions_XOnAVersionThatIsNotInstalledOrOnComposerDoesNothing(t *testing.T) {
	t.Parallel()

	for _, keys := range [][]string{{"x"}, {"end", "x"}} {
		m := newMachine(t, spanish, approvedScene())

		next, cmd := pressedStep(versionsOpen(t, m, 80, 24), keys...)
		if next.working() || cmd != nil || next.notice != nil {
			t.Errorf("after %v: working = %v, command = %v and notice = %v, want none", keys, next.working(), cmd != nil, next.notice)
		}
	}
}

func TestVersions_UUpdatesWhatIsBehind(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, behindScene())
	before := versionsOpen(t, m, 80, 24)
	mustSay(t, before, "8.4.27", "instalada, 8.4.28 ya salió", "2.10.1, 2.11.4 ya salió")

	after := changed(t, m, []string{"u"})

	mustSay(t, after, "8.4.28", "AL DÍA")

	if strings.Contains(on(after), "ya salió") {
		t.Errorf("the screen still says that something is out after the update:\n%s", on(after))
	}

	phar, err := os.ReadFile(m.versionsHome.ComposerPharPath())
	if err != nil || !strings.Contains(string(phar), "2.11.4") {
		t.Errorf("composer.phar = %q, %v, want the release 2.11.4", phar, err)
	}
}

func TestVersions_UWithNothingToUpdateSaysSo(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	after := changed(t, m, []string{"u"})

	mustSay(t, after, "LISTO  Todo está al día.", "● 8.4")
}

func TestVersions_UWithAVersionThatCannotBeUpdatedSaysWhyAndKeepsItsRow(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, behindScene())
	m.server.Fail(phpbuildtest.Build{Version: "8.4.28", Compiler: "vs17"}.Path(), phpbuildtest.WrongChecksum)

	after := changed(t, m, []string{"u"})

	patch, err := os.ReadFile(filepath.Join(m.home.Root(), "versions", "8.4", productVersionFile))
	if err != nil || string(patch) != "8.4.27" {
		t.Errorf("the patch of 8.4 = %q, %v, want it as it was: 8.4.27", patch, err)
	}

	mustSay(t, after, "no coincide con su suma SHA-256.", "comprueba que ningún", "8.4.27", "instalada, 8.4.28 ya salió")
}

func TestVersions_EnterOnComposerInstallsItWhenItIsMissing(t *testing.T) {
	t.Parallel()

	s := approvedScene()
	s.composer = ""
	m := newMachine(t, spanish, s)

	before := pressed(t, versionsOpen(t, m, 80, 24), "end")
	mustSay(t, before, "Composer .", "no instalado", "enter instala")

	after := changed(t, m, []string{"end", "enter"})

	phar, err := os.ReadFile(m.versionsHome.ComposerPharPath())
	if err != nil || !strings.Contains(string(phar), "2.11.4") {
		t.Errorf("composer.phar = %q, %v, want the release 2.11.4", phar, err)
	}

	mustSay(t, after, "AL DÍA", "LISTO")
}

func TestVersions_EnterOnComposerUpdatesItWhenItIsBehind(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, behindScene())

	before := pressed(t, versionsOpen(t, m, 80, 24), "end")
	mustSay(t, before, "2.10.1, 2.11.4 ya salió", "enter actualiza", "2.11.4 ya salió, y enter la instala.")

	after := changed(t, m, []string{"end", "enter"})

	phar, err := os.ReadFile(m.versionsHome.ComposerPharPath())
	if err != nil || !strings.Contains(string(phar), "2.11.4") {
		t.Errorf("composer.phar = %q, %v, want the release 2.11.4", phar, err)
	}

	mustSay(t, after, "AL DÍA")
}

func TestVersions_EnterOnComposerThatIsUpToDateDoesNothing(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())

	next, cmd := pressedStep(versionsOpen(t, m, 80, 24), "end", "enter")
	if next.working() || cmd != nil || next.notice != nil {
		t.Errorf("working = %v, command = %v and notice = %v, want none", next.working(), cmd != nil, next.notice)
	}

	if strings.Contains(on(next), "enter instala") || strings.Contains(on(next), "enter actualiza") {
		t.Errorf("the footer offers Enter on Composer that is up to date:\n%s", on(next))
	}
}

func TestVersions_RemovingAVersionTakesItsPendingChangesAndKeepsTheOthers(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())

	// One change in the global layer, one in 8.4 and one in 8.5.
	waiting := pressed(t, m.opened(t, 100, 30), "space", "right", "space", "right", "space")
	if got := waiting.pending(); got != 3 {
		t.Fatalf("pending changes = %d, want 3", got)
	}

	d := driven(t, pressed(t, waiting, "2", "down", "down"), nil)
	d.press("x")
	d.until(asking)
	d.press("s")

	// The 2 that stay are the ones of the global layer and of 8.5.
	d.until(func(m Model) bool { return d.worked && refreshed(m) && m.pending() == 2 })

	mustSay(t, pressed(t, d.m, "3"), "todas              8.5", "2 cambios sin guardar")
}

func TestVersions_XAsksTheMachineAndNotAListThatAnotherTerminalLeftBehind(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	open := versionsOpen(t, m, 80, 24)

	// The list says that 8.5 is the active version.
	if err := platform.SetJunction(m.home.CurrentPath(), phpinitest.VersionFolder(t, m.home, "8.4")); err != nil {
		t.Fatalf("make 8.4 the active version: %v", err)
	}

	asked := pressed(t, open, "down", "x")
	if !asking(asked) || asked.working() {
		t.Errorf("x on a version that is not active any more: asking = %v, working = %v, want the question:\n%s", asking(asked), asked.working(), on(asked))
	}

	mustSay(t, pressed(t, open, "down", "down", "x"), "ERROR", "PHP 8.4 es la versión activa.")
}
