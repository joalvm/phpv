package screen

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/versions"
)

// threeCurrent says that no package of threeRequired has a new version, and
// oneBehind that phpstan has one.
const (
	threeCurrent = `{"installed": [{"name": "laravel/installer", "latest": "v5.14.0", "latest-status": "up-to-date"},` +
		`{"name": "phpstan/phpstan", "latest": "2.1.31", "latest-status": "up-to-date"},` +
		`{"name": "friendsofphp/php-cs-fixer", "latest": "v3.92.0", "latest-status": "up-to-date"}]}`
	oneBehind = `{"installed": [{"name": "laravel/installer", "latest": "v5.14.0", "latest-status": "up-to-date"},` +
		`{"name": "phpstan/phpstan", "latest": "2.1.32", "latest-status": "semver-safe-update"},` +
		`{"name": "friendsofphp/php-cs-fixer", "latest": "v3.92.0", "latest-status": "up-to-date"}]}`
)

// answers makes composer.phar of m print, after its version, the lines of the
// script that says, which tell what composer global outdated answers.
func answers(t *testing.T, m machine, says ...string) {
	t.Helper()

	writeText(t, m.versionsHome.ComposerPharPath(), pharOf("2.11.4")+strings.Join(says, "\n")+"\n")
}

// globalsOpen returns the screen of a machine with threeInstalled, whose
// Composer answers document, on the tab Composer.
func globalsOpen(t *testing.T, s scene, document string, height int) Model {
	t.Helper()

	m := newMachine(t, spanish, s)
	m.options.Color = true
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+document)

	return composerOpen(t, m, 80, height)
}

// platformCheck writes the file that Composer writes in the global folder of
// m, which stops the commands under a PHP below the version id.
func platformCheck(t *testing.T, m machine, id string) {
	t.Helper()

	writeText(t, m.versionsHome.ComposerDir()+"/vendor/composer/platform_check.php",
		"<?php\nif (!(PHP_VERSION_ID >= "+id+")) {\n}\n")
}

// asked returns the screen of m on the tab Composer once it has read the disk,
// before Composer answers, with the command that asks it.
func asked(t *testing.T, m machine) (Model, tea.Cmd) {
	t.Helper()

	opened := m.opened(t, 80, 20)
	shown, read := opened.step(press("4"))

	for _, msg := range messagesOf(read) {
		if found, ok := msg.(composerMsg); ok {
			return shown.step(found)
		}
	}

	t.Fatal("the tab did not read Composer")

	return Model{}, nil
}

func TestComposerStates_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	open := globalsOpen(t, approvedScene(), oneBehind, 17)

	consoletest.Screen(t, "screen-composer", pressed(t, open, "down").View().Content)
}

func TestComposerStates_WarnsWithBothVersionsWhenTheActivePHPIsTooOld(t *testing.T) {
	t.Parallel()

	s := approvedScene()
	s.active = "8.4"
	m := newMachine(t, spanish, s)
	m.options.Color = true
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+oneBehind)
	platformCheck(t, m, "80500")

	open := pressed(t, composerOpen(t, m, 80, 18), "down", "down")

	consoletest.Screen(t, "screen-composer-platform", open.View().Content)
}

func TestComposerStates_SaysTheWholeVersionsOfTheSameMinor(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+threeCurrent)
	platformCheck(t, m, "80530")

	mustSay(t, composerOpen(t, m, 80, 20), "Tus paquetes globales piden PHP 8.5.30 y la activa es 8.5.13.")
}

func TestComposerStates_AsksComposerWithoutHoldingTheTabBack(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+oneBehind)

	waiting, ask := asked(t, m)
	spinner := waiting.composer.spinner.View()
	mustSay(t, waiting, "laravel/installer           5.14.0     "+spinner, "phpstan/phpstan             2.1.31     "+spinner)

	answered := settled(t, waiting, ask)
	mustSay(t, answered, "laravel/installer           5.14.0     al día", "phpstan/phpstan             2.1.31     2.1.32 disponible")
}

func TestComposerStates_WarnsOnceWhenComposerCannotTell(t *testing.T) {
	t.Parallel()

	const warning = "No se pudo saber si tus paquetes globales tienen una versión nueva:"

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stderr it broke", "exit 1")

	open := composerOpen(t, m, 80, 20)
	mustSay(t, open, "AVISO", warning)

	if strings.Contains(on(open), "5.14.0     al día") {
		t.Errorf("a state shows without an answer:\n%s", on(open))
	}

	// The next read says nothing of it again.
	open = pressed(t, open, "down")
	open.composer.abandon()

	if again := pressed(t, open, "down"); strings.Contains(on(again), warning) {
		t.Errorf("the screen warns twice:\n%s", on(again))
	}
}

func TestComposerStates_GivesUpOnAComposerThatDoesNotAnswer(t *testing.T) {
	t.Parallel()

	with := stand{options: func(o *versions.Options) { o.Composer = o.Composer.WithPHPWait(2 * time.Second) }}
	m := newMachineWith(t, spanish, approvedScene(), with)
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+threeCurrent)

	waiting, ask := asked(t, m)
	answers(t, m, "wait "+t.TempDir()+"/never")

	open := settled(t, waiting, ask)
	mustSay(t, open, "No se pudo saber", "laravel/installer           5.14.0")

	if strings.Contains(on(open), "5.14.0     al día") {
		t.Errorf("a state shows without an answer:\n%s", on(open))
	}
}

func TestComposerStates_DropsAnAnswerThatAChangeLeftBehind(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+oneBehind)

	waiting, ask := asked(t, m)
	late := messagesOf(ask)
	answers(t, m, "stdout "+threeCurrent)

	d := driven(t, pressed(t, waiting, "1"), nil)
	d.press("down", "down", "enter")
	after := d.finish()

	for _, msg := range late {
		after = updated(after, msg)
	}

	mustSay(t, pressed(t, after, "4"), "con PHP 8.4.28", "2.1.31     al día")
}
