package syncwindow

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

func TestModel_SaysWhatWasSavedAndWhatTheProjectLacks(t *testing.T) {
	t.Parallel()

	machine := shop(t, "gd", "intl")
	s := machine.build(t)
	m := openSite(t, s, spanish(27))
	// Composer sees gd and intl once the save turns them on.
	writeFile(t, s.h.ComposerPharPath(), composerAnswer(append(machine.seen, "gd", "intl")))

	got := driven(t, m).press("ctrl+s")
	saved := got.until(func() bool { return !got.m.running() && strings.Contains(shown(got.m), "LISTO") })

	consoletest.Screen(t, "sync-saved", shown(saved))
}

// saved presses keys in the window of d and waits until the save ends and the
// window shows want.
func saved(t *testing.T, d *driver, want string, keys ...string) Model {
	t.Helper()

	d.press(keys...)

	return d.until(func() bool { return !d.m.running() && strings.Contains(shown(d.m), want) })
}

// versionFile returns the path of the file name of PHP 8.5 in s.
func versionFile(t *testing.T, s site, name string) string {
	t.Helper()

	dir, err := s.h.VersionPath("8.5")
	if err != nil {
		t.Fatalf("VersionPath() error = %v", err)
	}

	return filepath.Join(dir, name)
}

// readFile returns the text of the file at path.
func readFile(t *testing.T, path string) string {
	t.Helper()

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(text)
}

func TestModel_SavesBothTabsAndSaysWhatPHPCannotLoad(t *testing.T) {
	t.Parallel()

	s := shop(t, "gd", "intl").build(t)
	phpexectest.CannotLoad(t, versionFile(t, s, ""), "intl")
	m := press(openSite(t, s, plain()), "2", "/", "memory_limit", "enter", "enter",
		"backspace", "backspace", "backspace", "backspace", "1G", "enter")

	got := saved(t, driven(t, m), "Saved in PHP 8.5.", "ctrl+s")

	mustShow(t, got, "intl", "cannot load")

	ini := readFile(t, versionFile(t, s, "php.ini"))
	if !strings.Contains(ini, "php_gd.dll") || strings.Contains(ini, "php_intl.dll") || !strings.Contains(ini, "1G") {
		t.Errorf("the php.ini has not gd and 1G without intl:\n%s", ini)
	}
}

func TestModel_WhatTheUserUnmarkedStaysUnmarkedAfterASave(t *testing.T) {
	t.Parallel()

	s := shop(t, "gd", "intl").build(t)

	// The cursor starts on gd.
	got := saved(t, driven(t, press(openSite(t, s, plain()), "space")), "Saved in PHP 8.5.", "ctrl+s")

	if got.config.Pending() != 0 || got.config.Changed() {
		t.Errorf("after the save %d changes wait and changed = %t", got.config.Pending(), got.config.Changed())
	}

	ini := readFile(t, versionFile(t, s, "php.ini"))
	if strings.Contains(ini, "php_gd.dll") || !strings.Contains(ini, "php_intl.dll") {
		t.Errorf("the php.ini has gd or lacks intl:\n%s", ini)
	}
}

func TestModel_AsksBeforeItWritesAPHPIniEditedByHand(t *testing.T) {
	t.Parallel()

	for _, force := range []bool{false, true} {
		t.Run(strconv.FormatBool(force), func(t *testing.T) {
			t.Parallel()

			s := shop(t, "gd", "intl").build(t)
			ini := versionFile(t, s, "php.ini")
			writeFile(t, ini, readFile(t, ini)+"; by hand\n")

			m := openSite(t, s, plain())
			m.opts.Force = force
			m.config = m.lists()
			m = drain(m, m.config.Init())
			d := driven(t, m)

			if force {
				saved(t, d, "Saved in PHP 8.5.", "ctrl+s")
			} else {
				saved(t, d, "Write it again?", "ctrl+s")
				mustShow(t, d.m, "was edited by hand")
				saved(t, d, "Saved in PHP 8.5.", "y")
			}

			if got := readFile(t, ini+".phpv-bak"); !strings.Contains(got, "; by hand") {
				t.Errorf("the backup has not the hand edit:\n%s", got)
			}
		})
	}
}

func TestModel_AnotherPhpvHoldingTheLockStopsTheSave(t *testing.T) {
	t.Parallel()

	s := shop(t, "gd", "intl").build(t)
	s.ini = phpini.New(home.New(s.h.Root(), home.Options{LockWait: 10 * time.Millisecond, ProductVersion: readProductVersion}))
	m := openSite(t, s, plain())

	holder, err := s.h.Lock(t.Context())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	got := saved(t, driven(t, m), "Another phpv holds the lock", "ctrl+s")

	if got.last == nil || got.config.Pending() == 0 {
		t.Errorf("last error = %v and %d changes wait, want the error and the changes", got.last, got.config.Pending())
	}
}

func TestModel_SavesItsVersionWhenAnotherTerminalChangedThePHP(t *testing.T) {
	t.Parallel()

	s := tienda(t).build(t)
	m := openSite(t, s, plain())

	other, err := s.h.VersionPath("8.4")
	if err != nil {
		t.Fatalf("VersionPath() error = %v", err)
	}

	if err := platform.SetJunction(s.h.CurrentPath(), other); err != nil {
		t.Fatalf("make 8.4 the active version: %v", err)
	}

	d := driven(t, m)
	saved(t, d, "Saved in PHP 8.5.", "ctrl+s")

	if ini := readFile(t, versionFile(t, s, "php.ini")); !strings.Contains(ini, "php_gd.dll") {
		t.Errorf("the php.ini of 8.5 has not gd:\n%s", ini)
	}

	// The report read after the save is of 8.4: the window says that, and
	// nothing of what 8.4 lacks under the version that it saved.
	mustShow(t, d.m, "PHP 8.4 is now the active one")

	if strings.Contains(shown(d.m), "lacks") {
		t.Errorf("the result of the save says what another PHP lacks:\n%s", shown(d.m))
	}

	// No warning waits to say it again.
	if got := shown(d.press("down").m); strings.Contains(got, "now the active one") {
		t.Errorf("the change of PHP is said twice:\n%s", got)
	}
}

func TestModel_SaysNothingOfTheProjectAfterASaveThatLeavesNoActivePHP(t *testing.T) {
	t.Parallel()

	s := tienda(t).build(t)
	m := openSite(t, s, plain())

	if err := os.Remove(s.h.CurrentPath()); err != nil {
		t.Fatalf("leave no active PHP: %v", err)
	}

	got := saved(t, driven(t, m), "Saved in PHP 8.5.", "ctrl+s")

	for _, unwanted := range []string{"lacks", "has everything"} {
		if strings.Contains(shown(got), unwanted) {
			t.Errorf("the result of the save speaks of a project with no PHP:\n%s", shown(got))
		}
	}
}

func TestModel_TheReadAfterASaveDoesNotCoverItsResult(t *testing.T) {
	t.Parallel()

	m := press(open(t, refused(), plain()), "esc", "/", "bz2", "enter", "space")

	d := driven(t, m)
	saved(t, d, "Saved in PHP 8.5.", "ctrl+s")

	// The warning of the project waits behind the result.
	if strings.Contains(shown(d.m), "WARNING") {
		t.Errorf("a warning covers the result of the save:\n%s", shown(d.m))
	}

	saved(t, d, "WARNING", "down")
}
