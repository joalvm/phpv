package versions

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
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
	want := "phpv: PHP 8.4 está en uso, así que Windows no deja que phpv mueva su carpeta. Cierra las terminales y los programas abiertos en " +
		dir + " y vuelve a ejecutar el comando.\n"

	if got.code != 1 || got.stderr != want {
		t.Errorf("phpv uninstall 8.4 in Spanish while a terminal holds it = %+v, want exit 1 and %q", got, want)
	}
}

func TestUninstall_LeavesTheFolderToTheProgramThatRunsFromIt(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	runFrom(t, filepath.Join(h.VersionsDir(), "8.4", "php.exe"))

	got := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "8.4")
	if got.code != 0 || got.stdout != "Removed PHP 8.4.\n" || !strings.Contains(got.stderr, "phpv removes it on a later run") {
		t.Errorf("phpv uninstall 8.4 while its php.exe runs = %+v, want it removed and a note", got)
	}

	if installed, err := h.Installed(); err != nil || len(installed) != 1 {
		t.Errorf("Installed() after uninstall(8.4) = %v, %v, want only 8.5", installed, err)
	}
}

// isInUse reports whether err says that Windows refused to move a
// version folder.
func isInUse(err error) bool {
	_, ok := errors.AsType[*home.InUseError](err)

	return ok
}
