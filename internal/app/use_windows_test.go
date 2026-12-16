package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
)

// phpv finds the php of the PATH by the extensions of PATHEXT, which only
// Windows has.

func TestUse_SwitchesTheActiveVersion(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	m.activate(t, "8.4")
	m.path = m.current()

	assertOutput(t, []string{"use", "8.5"}, m.run("use", "8.5"), printed("Using PHP 8.5 (8.5.13).\n"))

	target, err := platform.ReadJunction(m.current())
	if want := filepath.Join(m.root, "versions", "8.5"); err != nil || filepath.Clean(target) != want {
		t.Errorf("after phpv use 8.5, current points at %q, %v, want %q", target, err, want)
	}

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.13\n"))
	assertOutput(t, []string{"use", "8.4"}, m.in("es").run("use", "8.4"), printed("Usando PHP 8.4 (8.4.16).\n"))
	assertJSON(t, m, []string{"use", "8.5"}, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "", "other_php": ""})
}

func TestUse_WarnsOnStderrWhenPHPInThePathIsNotTheActiveOne(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	other := filepath.Join(t.TempDir(), "other php")
	writePHP(t, other, "7.4.33")

	use := []string{"use", "8.5"}

	assertOutput(t, use, m.run(use...), run{stdout: "Using PHP 8.5 (8.5.13).\n",
		stderr: "No php is in the PATH. Run phpv setup, then open a new terminal.\n"})
	assertOutput(t, use, m.in("es").run(use...), run{stdout: "Usando PHP 8.5 (8.5.13).\n",
		stderr: "No hay ningún php en el PATH. Ejecuta phpv setup y abre una terminal nueva.\n"})
	assertJSON(t, m, use, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "php_not_in_path", "other_php": ""})

	m.path = other + string(os.PathListSeparator) + m.current()

	assertOutput(t, use, m.run(use...), run{stdout: "Using PHP 8.5 (8.5.13).\n",
		stderr: "The first php in the PATH is not the active one: it is in " + other + ".\n"})
	assertOutput(t, use, m.in("es").run(use...), run{stdout: "Usando PHP 8.5 (8.5.13).\n",
		stderr: "El primer php del PATH no es el de la versión activa: está en " + other + ".\n"})
	assertJSON(t, m, use, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "other_php_first", "other_php": other})
}

func TestUse_NamesTheMinorVersionOnceWhenItsPatchCannotBeRead(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16"})
	writePHP(t, filepath.Join(m.root, "versions", "8.5"), "")
	m.path = m.current()

	use := []string{"use", "8.5"}
	assertOutput(t, use, m.run(use...), printed("Using PHP 8.5.\n"))
	assertOutput(t, use, m.in("es").run(use...), printed("Usando PHP 8.5.\n"))
	assertJSON(t, m, use, 0, map[string]any{"minor": "8.5", "patch": "", "path_warning": "", "other_php": ""})
	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5\n"))
}
