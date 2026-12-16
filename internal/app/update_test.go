package app_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// outdatedMachine returns a machine where 8.4.15 and 8.5.12 are installed
// and 8.5 is active, served by a fake downloads.php.net that publishes
// 8.4.16 and 8.5.13, and those two builds.
func outdatedMachine(t *testing.T) (machine, *phpbuildtest.Server, []phpbuildtest.Build) {
	t.Helper()

	builds := []phpbuildtest.Build{fakeBuild(t, "8.4.16", ""), fakeBuild(t, "8.5.13", "")}
	m, server := newMachine(t, map[string]string{"8.4": "8.4.15", "8.5": "8.5.12"}).serve(t, builds...)
	m.activate(t, "8.5")

	return m, server, builds
}

func TestUpdate_MovesOneVersionThenEveryVersion(t *testing.T) {
	t.Parallel()

	m, server, builds := outdatedMachine(t)

	assertOutput(t, []string{"update", "8.4"}, m.run("update", "8.4"), run{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\n",
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\n",
	})

	assertOutput(t, []string{"update"}, m.in("es").run("update"), run{
		stdout: "PHP 8.4 está al día: 8.4.16.\nPHP 8.5 actualizada de 8.5.12 a 8.5.13.\n",
		stderr: "Descargando " + server.URL + builds[1].Path() + ".\n",
	})

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.13\n"))
	assertJSON(t, m, []string{"update"}, 0, map[string]any{
		"versions": []any{
			map[string]any{"minor": "8.4", "from": "8.4.16", "to": "8.4.16", "status": "current", "reason": "", "error": nil, "notices": []any{}, "aside_later": "", "source": ""},
			map[string]any{"minor": "8.5", "from": "8.5.13", "to": "8.5.13", "status": "current", "reason": "", "error": nil, "notices": []any{}, "aside_later": "", "source": ""},
		},

		// An update that stages nothing starts no PHP, so it checks no
		// runtime.
		"vc_runtime": map[string]any{"needed": "", "installed": "", "enough": true, "outcome": ""},
		"composer":   map[string]any{"outcome": "absent", "from": "", "to": ""},
	})
}

func TestUpdate_KeepsTheDLLsAddedByHand(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)
	xdebug := platformtest.PE{Exports: []string{"zend_extension_entry"}}

	if err := os.MkdirAll(filepath.Join(m.version("8.5"), "ext"), 0o750); err != nil {
		t.Fatal(err)
	}

	platformtest.WritePE(t, filepath.Join(m.version("8.5"), "ext", "php_xdebug.dll"), xdebug)
	writeLayer(t, m, "8.5", "[extensions]\nxdebug = true\n")

	m.succeed(t, "update", "8.5")

	if _, err := os.Stat(filepath.Join(m.version("8.5"), "ext", "php_xdebug.dll")); err != nil {
		t.Errorf("the php_xdebug.dll added by hand to 8.5.12 is not in 8.5.13: %v", err)
	}

	ini, err := os.ReadFile(filepath.Join(m.version("8.5"), "php.ini"))
	if err != nil || !strings.Contains(string(ini), "\nzend_extension=php_xdebug.dll\n") {
		t.Errorf("the php.ini of 8.5.13 = %q, %v, want it to load xdebug", ini, err)
	}
}

// writeLayer writes text as the layer of minor on the machine.
func writeLayer(t *testing.T, m machine, minor, text string) {
	t.Helper()

	config := filepath.Join(m.root, "config")
	if err := os.MkdirAll(config, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(config, minor+".toml"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUpdate_StopsOnAPHPIniEditedByHandUntilForced(t *testing.T) {
	t.Parallel()

	m, server, builds := outdatedMachine(t)
	edited := filepath.Join(m.version("8.5"), "php.ini")

	if err := os.WriteFile(edited, []byte("; my own php.ini\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	update := []string{"update"}
	assertOutput(t, update, m.run(update...),
		failed(1, consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.5 by hand", "Keep the edits with phpv ini import, or run the command again with --force to overwrite them")))
	assertJSON(t, m, update, 1, errorJSON("php_ini_edited", "Someone edited the php.ini of PHP 8.5 by hand",
		"Keep the edits with phpv ini import, or run the command again with --force to overwrite them"))

	// Nothing was downloaded: every version keeps its patch.
	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.12\n"))

	assertOutput(t, []string{"update", "--force"}, m.run("update", "--force"), run{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\nUpdated PHP 8.5 from 8.5.12 to 8.5.13.\n",
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\nDownloading " + server.URL + builds[1].Path() + ".\n",
	})
}

func TestUpdate_ReportsWhatItCannotUpdate(t *testing.T) {
	t.Parallel()

	m, _ := newMachine(t, nil).serve(t)

	assertOutput(t, []string{"update"}, m.run("update"),
		failed(1, consoletest.ErrorBlock("No PHP version is installed", "Install one with phpv install 8.5")))
	assertOutput(t, []string{"update", "8.5"}, m.in("es").run("update", "8.5"),
		failed(1, consoletest.ErrorBlock("PHP 8.5 no está instalada", "Instálala con phpv install 8.5")))
	assertOutput(t, []string{"update", "8.4", "8.5"}, m.run("update", "8.4", "8.5"),
		failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv update\" must be 1", "Run phpv update --help")))
}

func TestUninstall_RemovesAVersionAndKeepsItsLayer(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	m.activate(t, "8.5")
	writeLayer(t, m, "8.4", "[settings]\nmemory_limit = \"512M\"\n")

	uninstall := []string{"uninstall", "8.4"}
	assertOutput(t, uninstall, m.run(uninstall...), printed(
		consoletest.Done("PHP 8.4 removed.")+consoletest.Detail("Its settings stay in config\\8.4.toml, in case you install it again.")))

	if _, err := os.Lstat(m.version("8.4")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of 8.4 after phpv uninstall 8.4: %v, want it gone", err)
	}

	if layer, err := os.ReadFile(filepath.Join(m.root, "config", "8.4.toml")); err != nil || string(layer) != "[settings]\nmemory_limit = \"512M\"\n" {
		t.Errorf("the layer of 8.4 after phpv uninstall 8.4 = %q, %v, want it as it was", layer, err)
	}

	assertOutput(t, uninstall, m.in("es").run(uninstall...),
		failed(1, consoletest.ErrorBlock("PHP 8.4 no está instalada", "Instálala con phpv install 8.4")))
	assertOutput(t, []string{"uninstall", "8.5"}, m.run("uninstall", "8.5"),
		failed(1, consoletest.ErrorBlock("PHP 8.5 is the active version", "Make another version active with phpv use, then run the command again")))
	assertJSON(t, m, []string{"uninstall", "8.5"}, 1, errorJSON("version_active", "PHP 8.5 is the active version",
		"Make another version active with phpv use, then run the command again"))
}

func TestUpdate_PutsBackTheVersionThatAnInterruptedUpdateSetAside(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, server := newMachine(t, map[string]string{"8.4": "8.4.16"}).serve(t, build)

	// An update killed between setting 8.5.12 aside and moving the new
	// build in leaves 8.5 without a folder, and current dangling. An
	// older update left 8.5.9 set aside too.
	writePHP(t, m.version("8.5"), "8.5.12")
	m.activate(t, "8.5")

	if err := os.Rename(m.version("8.5"), filepath.Join(m.root, "versions", ".prev-8.5-AAAAAA")); err != nil {
		t.Fatal(err)
	}

	writePHP(t, filepath.Join(m.root, "versions", ".prev-8.5-ZZZZZZ"), "8.5.9")
	writePHP(t, filepath.Join(m.root, "versions", ".tmp-8.5"), "8.5.13")

	update := []string{"update", "8.5"}
	assertOutput(t, update, m.run(update...), run{
		stdout: "Updated PHP 8.5 from 8.5.12 to 8.5.13.\n",
		stderr: "Downloading " + server.URL + build.Path() + ".\n",
	})

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.13\n"))

	entries, err := os.ReadDir(filepath.Join(m.root, "versions"))
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	if diff := cmp.Diff([]string{"8.4", "8.5"}, names); diff != "" {
		t.Errorf("the folders of versions after the update (-want +got):\n%s", diff)
	}
}
