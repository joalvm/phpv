package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

const readOnlyHint = "Clear the read-only attribute of that file, then run the command again"

// readOnlyMachine returns the machine of the ext tests with gd on in its
// global layer, so the layer and the php.ini files exist.
func readOnlyMachine(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)
	m.succeed(t, "ext", "enable", "gd")

	return m
}

// files returns the global layer and the php.ini of 8.4 and 8.5 of the
// machine, to compare before and after a command.
func (m machine) files(t *testing.T) [3]string {
	t.Helper()

	return [3]string{m.layerText(t, ""), m.iniOf(t, "8.4"), m.iniOf(t, "8.5")}
}

// assertReadOnly fails unless phpv args stops at the read-only file path
// with code file_read_only, in text and in --json, and the files of the
// machine keep their content.
func assertReadOnly(t *testing.T, m machine, args []string, path string) {
	t.Helper()

	before := m.files(t)
	message := path + " is read-only"

	assertOutput(t, args, m.run(args...), failed(1, consoletest.ErrorBlock(consoletest.Piece(path)+" is read-only", readOnlyHint)))
	assertJSON(t, m, args, 1, errorJSON("file_read_only", message, readOnlyHint))

	if after := m.files(t); after != before {
		t.Errorf("the files after phpv %v = %q, want them as they were: %q", args, after, before)
	}
}

func TestExt_AReadOnlyGlobalLayerStopsTheCommandWhateverTheForce(t *testing.T) {
	t.Parallel()

	m := readOnlyMachine(t)
	layer := filepath.Join(m.root, "config", "global.toml")
	platformtest.ReadOnly(t, layer)

	assertReadOnly(t, m, []string{"ext", "disable", "gd"}, layer)
	assertReadOnly(t, m, []string{"ext", "disable", "gd", "--force"}, layer)
}

func TestExt_AReadOnlyPHPIniOfOneVersionStopsTheCommandForEveryVersion(t *testing.T) {
	t.Parallel()

	m := readOnlyMachine(t)
	ini := filepath.Join(m.version("8.5"), "php.ini")
	platformtest.ReadOnly(t, ini)

	assertReadOnly(t, m, []string{"ext", "disable", "gd"}, ini)
	assertReadOnly(t, m, []string{"ext", "disable", "gd", "--force"}, ini)
}

func TestExt_AReadOnlyFileIsReportedInSpanishToo(t *testing.T) {
	t.Parallel()

	m := readOnlyMachine(t)
	layer := filepath.Join(m.root, "config", "global.toml")
	platformtest.ReadOnly(t, layer)

	enable := []string{"ext", "disable", "gd"}
	assertOutput(t, enable, m.in("es").run(enable...), failed(1, consoletest.ErrorBlock(consoletest.Piece(layer)+" es de solo lectura", "Quita el atributo de solo lectura de ese archivo y vuelve a ejecutar el comando")))
}

func TestExt_ANamedHandEditComesBeforeAReadOnlyPHPIni(t *testing.T) {
	t.Parallel()

	m := readOnlyMachine(t)
	ini := filepath.Join(m.version("8.5"), "php.ini")

	edited := append([]byte(m.iniOf(t, "8.5")), "memory_limit = 1G\n"...)
	if err := os.WriteFile(ini, edited, 0o600); err != nil {
		t.Fatal(err)
	}

	platformtest.ReadOnly(t, ini)

	enable := []string{"ext", "disable", "gd"}
	assertOutput(t, enable, m.run(enable...), failed(1, consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.5 by hand", "Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it")))

	assertReadOnly(t, m, append(enable, "--force"), ini)
}
