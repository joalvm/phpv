package versions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestUninstall_RefusesAVersionThatATerminalHolds(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	dir := filepath.Join(h.VersionsDir(), "8.4")
	openTerminal(t, dir)

	_, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4")
	if !isInUse(err) {
		t.Errorf("uninstall(8.4) while a terminal works in it error = %v, want a *home.InUseError", err)
	}

	assertPatch(t, h, "8.4", "8.4.16")

	got := runCommand(t, "es", serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "8.4")
	want := consoletest.ErrorBlock("PHP 8.4 está en uso, así que Windows no deja que phpv mueva su carpeta", "Cierra las terminales y los programas abiertos en "+consoletest.Piece(dir)+" y vuelve a ejecutar el comando")

	if got.code != 1 || got.stderr != want {
		t.Errorf("phpv uninstall 8.4 in Spanish while a terminal holds it = %+v, want exit 1 and %q", got, want)
	}
}

func TestUninstall_LeavesTheFolderToTheProgramThatRunsFromIt(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	runFrom(t, filepath.Join(h.VersionsDir(), "8.4", "php.exe"))

	got := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "8.4")

	aside, err := filepath.Glob(filepath.Join(h.VersionsDir(), ".old-8.4-*"))
	if err != nil || len(aside) != 1 {
		t.Fatalf("the folders set aside by uninstall(8.4) = %v, %v, want one", aside, err)
	}

	want := consoletest.Warning("A running program still uses "+consoletest.Piece(aside[0])+", so phpv removes it on a later run.") +
		consoletest.Done("PHP 8.4 removed.")
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("phpv uninstall 8.4 while its php.exe runs = %+v, want exit 0, the warning and the end on stdout, and %q", got, want)
	}

	if installed, err := h.Installed(); err != nil || len(installed) != 1 {
		t.Errorf("Installed() after uninstall(8.4) = %v, %v, want only 8.5", installed, err)
	}
}

func TestUninstall_LeavesTheFolderToTheProgramThatLoadedItsDLL(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	platformtest.LoadDLL(t, filepath.Join(h.VersionsDir(), "8.4", "php8ts.dll"))

	got := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "8.4", "--json")
	if want := map[string]any{"minor": "8.4", "removed": false}; got.code != 0 || !cmp.Equal(decodeJSON(t, got), any(want)) {
		t.Errorf("phpv uninstall 8.4 --json while a program uses its php8ts.dll = %+v, want exit 0 and %v", got, want)
	}

	if installed, err := h.Installed(); err != nil || len(installed) != 1 {
		t.Errorf("Installed() after uninstall(8.4) = %v, %v, want only 8.5", installed, err)
	}
}

func TestUninstall_RemovesForGoodAnOldPatchThatAProgramStillRunsFrom(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})

	// An update of 8.4 set its old patch aside while a php -S ran from it,
	// so the folder outlived the update.
	previous := filepath.Join(h.VersionsDir(), ".prev-8.4-AAAAAA")
	if err := os.MkdirAll(previous, 0o750); err != nil {
		t.Fatal(err)
	}

	runFrom(t, filepath.Join(previous, "php.exe"))

	got := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "8.4")
	if got.code != 0 || got.stdout != consoletest.Done("PHP 8.4 removed.") || got.stderr != "" {
		t.Fatalf("phpv uninstall 8.4 while a program runs from its old patch = %+v, want it removed", got)
	}

	if _, err := h.Clean(); err != nil {
		t.Fatalf("Clean() after uninstall(8.4) error = %v", err)
	}

	if installed, err := h.Installed(); err != nil || len(installed) != 1 || installed[0] != "8.5" {
		t.Errorf("Installed() after uninstall(8.4) and a clean-up = %v, %v, want only 8.5", installed, err)
	}
}

// isInUse reports whether err says that Windows refused to move a
// version folder.
func isInUse(err error) bool {
	_, ok := errors.AsType[*home.InUseError](err)

	return ok
}

func TestUninstall_SaysThatAProgramHoldsAVersionWithoutItsFolder(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})

	previous := filepath.Join(h.VersionsDir(), ".prev-8.4-AAAAAA")
	if err := os.MkdirAll(previous, 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(previous, "php.exe"), "")
	openTerminal(t, previous)

	_, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4")
	if !isInUse(err) {
		t.Errorf("uninstall(8.4) while a program holds its only folder error = %v, want a *home.InUseError", err)
	}

	if _, err := os.Stat(filepath.Join(previous, "php.exe")); err != nil {
		t.Errorf("stat the php.exe of the held folder = %v, want it kept", err)
	}
}
