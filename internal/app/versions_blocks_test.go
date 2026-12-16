package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
)

func TestList_PrintsTheInstalledVersionsAndMarksTheActiveOne(t *testing.T) {
	t.Parallel()

	none := newMachine(t, nil)
	one := newMachine(t, map[string]string{"8.5": "8.5.13"})
	one.activate(t, "8.5")

	two := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	two.activate(t, "8.4")

	list := []string{"list"}

	for _, tc := range []struct {
		name string
		got  run
	}{
		{"none_english", none.run(list...)},
		{"none_spanish", none.in("es").run(list...)},
		{"one_english", one.run(list...)},
		{"two_spanish", two.in("es").run(list...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertPrintedGolden(t, tc.got)
		})
	}

	assertJSON(t, none, list, 0, map[string]any{"versions": []any{}})
	assertJSON(t, two, list, 0, map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "active": true},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "active": false},
	}})
}

func TestList_RemoteNamesTheUpdateOfAnOlderPatch(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t,
		phpbuildtest.Build{Version: "8.4.16", Compiler: "vs17"},
		phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"},
	)
	server.SetSupport(t, map[string]string{"8.4": "security", "8.5": "stable"})

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"})
	m.downloadsURL = server.URL

	remote := []string{"list", "--remote"}

	for _, tc := range []struct {
		name string
		got  run
	}{
		{"english", m.run(remote...)},
		{"spanish", m.in("es").run(remote...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertPrintedGolden(t, tc.got)
		})
	}

	assertJSON(t, m, remote, 0, map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "security"},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "8.5.1", "support": "supported"},
	}})
}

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
		consoletest.Warning("No php.exe is in the PATH.")+consoletest.Next("Run phpv setup, then open a new terminal")+
			consoletest.Done("PHP 8.5.13 is the active version.")+consoletest.Detail("For every terminal, the IDE and Composer.")))
	assertOutput(t, use, m.in("es").run(use...), printed(
		consoletest.Block("AVISO", "No hay ningún php.exe en el PATH.")+consoletest.Next("Ejecuta phpv setup y abre una terminal nueva")+
			consoletest.Block("LISTO", "PHP 8.5.13 es la versión activa.")+consoletest.Detail("Para todas las terminales, el IDE y Composer.")))
	assertJSON(t, m, use, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "php_not_in_path", "other_php": ""})

	m.path = other + string(os.PathListSeparator) + m.current()

	assertOutput(t, use, m.run(use...), printed(
		consoletest.Warning("The first php.exe in the PATH is not the active one: it is in "+consoletest.Piece(other)+".")+
			consoletest.Next("See how to remove it with phpv doctor")+
			consoletest.Done("PHP 8.5.13 is the active version.")+consoletest.Detail("For every terminal, the IDE and Composer.")))
	assertOutput(t, use, m.in("es").run(use...), printed(
		consoletest.Block("AVISO", "El primer php.exe del PATH no es el de la versión activa: está en "+consoletest.Piece(other)+".")+
			consoletest.Next("Mira cómo quitarlo con phpv doctor")+
			consoletest.Block("LISTO", "PHP 8.5.13 es la versión activa.")+consoletest.Detail("Para todas las terminales, el IDE y Composer.")))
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
		consoletest.Done("PHP 8.5 is the active version.")+consoletest.Detail("For every terminal, the IDE and Composer.")))
	assertOutput(t, use, m.in("es").run(use...), printed(
		consoletest.Block("LISTO", "PHP 8.5 es la versión activa.")+consoletest.Detail("Para todas las terminales, el IDE y Composer.")))
	assertJSON(t, m, use, 0, map[string]any{"minor": "8.5", "patch": "", "path_warning": "", "other_php": ""})
	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5\n"))
}
