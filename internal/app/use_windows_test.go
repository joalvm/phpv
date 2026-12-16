package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/platform"
)

// phpv finds the php of the PATH by the extensions of PATHEXT, which only
// Windows has.

func TestUse_SwitchesTheActiveVersion(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	m.activate(t, "8.4")
	m.path = m.current()

	english := m.run("use", "8.5")

	target, err := platform.ReadJunction(m.current())
	if want := filepath.Join(m.root, "versions", "8.5"); err != nil || filepath.Clean(target) != want {
		t.Errorf("after phpv use 8.5, current points at %q, %v, want %q", target, err, want)
	}

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.13\n"))
	spanish := m.in("es").run("use", "8.4")

	assertJSON(t, m, []string{"use", "8.5"}, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "", "other_php": ""})

	t.Run("english", func(t *testing.T) {
		t.Parallel()

		assertPrintedGolden(t, english)
	})

	t.Run("spanish", func(t *testing.T) {
		t.Parallel()

		assertPrintedGolden(t, spanish)
	})
}

func TestUse_WarnsWhenPHPInThePathIsNotTheActiveOne(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	other := filepath.Join(t.TempDir(), "other php")
	writePHP(t, other, "7.4.33")

	use := []string{"use", "8.5"}

	assertOutput(t, use, m.run(use...), printed(
		consoletest.Warning("No php is in the PATH.")+consoletest.Next("Run phpv setup, then open a new terminal")+
			consoletest.Done("PHP 8.5.13 is the active version.")+consoletest.Detail("It reaches every terminal, the IDE and Composer.")))
	assertOutput(t, use, m.in("es").run(use...), printed(
		consoletest.Block("AVISO", "No hay ningún php en el PATH.")+consoletest.Next("Ejecuta phpv setup y abre una terminal nueva")+
			consoletest.Block("LISTO", "PHP 8.5.13 es la versión activa.")+consoletest.Detail("Vale para todas las terminales, el IDE y Composer.")))
	assertJSON(t, m, use, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "php_not_in_path", "other_php": ""})

	m.path = other + string(os.PathListSeparator) + m.current()

	assertOutput(t, use, m.run(use...), printed(
		consoletest.Warning("The first php in the PATH is not the active one: it is in "+consoletest.Piece(other)+".")+
			consoletest.Next("See how to remove it with phpv doctor")+
			consoletest.Done("PHP 8.5.13 is the active version.")+consoletest.Detail("It reaches every terminal, the IDE and Composer.")))
	assertOutput(t, use, m.in("es").run(use...), printed(
		consoletest.Block("AVISO", "El primer php del PATH no es el de la versión activa: está en "+consoletest.Piece(other)+".")+
			consoletest.Next("Mira cómo quitarlo con phpv doctor")+
			consoletest.Block("LISTO", "PHP 8.5.13 es la versión activa.")+consoletest.Detail("Vale para todas las terminales, el IDE y Composer.")))
	assertJSON(t, m, use, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "other_php_first", "other_php": other})
}

func TestUse_NamesTheMinorVersionOnceWhenItsPatchCannotBeRead(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16"})
	writePHP(t, filepath.Join(m.root, "versions", "8.5"), "")
	m.path = m.current()

	use := []string{"use", "8.5"}
	assertOutput(t, use, m.run(use...), printed(
		consoletest.Done("PHP 8.5 is the active version.")+consoletest.Detail("It reaches every terminal, the IDE and Composer.")))
	assertOutput(t, use, m.in("es").run(use...), printed(
		consoletest.Block("LISTO", "PHP 8.5 es la versión activa.")+consoletest.Detail("Vale para todas las terminales, el IDE y Composer.")))
	assertJSON(t, m, use, 0, map[string]any{"minor": "8.5", "patch": "", "path_warning": "", "other_php": ""})
	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5\n"))
}
