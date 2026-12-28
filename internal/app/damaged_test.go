package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// damaged returns extMachine with active as the active version and 8.4
// without its php.exe.
func damaged(t *testing.T, active string) machine {
	t.Helper()

	m := extMachine(t)
	m.succeed(t, "use", active)
	m.writeProject(t, laravelLike())

	if err := os.Remove(filepath.Join(m.version("8.4"), "php.exe")); err != nil {
		t.Fatal(err)
	}

	return m
}

// assertDamaged fails unless phpv args ends with the error of a damaged 8.4,
// in text and with --json.
func assertDamaged(t *testing.T, m machine, args ...string) {
	t.Helper()

	want := consoletest.ErrorBlock("PHP 8.4 is missing php.exe", "Repair PHP 8.4 with phpv install 8.4")
	if got := m.run(args...); got.code != 1 || got.stderr != want {
		t.Errorf("phpv %v = exit %d, stderr %q, want exit 1 and %q", args, got.code, got.stderr, want)
	}

	got := m.run(append(args, "--json")...)
	if code := decodeError(t, got.stdout).Error.Code; got.code != 1 || code != "version_damaged" {
		t.Errorf("phpv %v --json = exit %d, code %q, want exit 1 and version_damaged", args, got.code, code)
	}
}

func TestDamaged_ACommandThatAsksForTheVersionSaysWhatItLacks(t *testing.T) {
	t.Parallel()

	m := damaged(t, "8.5")

	for _, args := range [][]string{
		{"use", "8.4"},
		{"ext", "enable", "gd", "--php", "8.4"},
		{"ext", "disable", "gd", "--php", "8.4"},
		{"ext", "list", "--php", "8.4"},
		{"ini", "set", "memory_limit", "1G", "--php", "8.4"},
		{"ini", "unset", "memory_limit", "--php", "8.4"},
		{"ini", "get", "memory_limit", "--php", "8.4"},
		{"ini", "list", "--php", "8.4"},
		{"ini", "import", "--php", "8.4"},
		{"ini", "path", "--php", "8.4"},
	} {
		assertDamaged(t, m, args...)
	}

	if layer := m.layerOf(t, "8.4"); layer != "" {
		t.Errorf("the layer of 8.4 = %q, want none written", layer)
	}
}

func TestDamaged_ACommandThatAsksForTheActiveVersionSaysWhatItLacks(t *testing.T) {
	t.Parallel()

	m := damaged(t, "8.4")

	for _, args := range [][]string{{"current"}, {"ini", "get", "memory_limit"}, {"sync"}} {
		assertDamaged(t, m, args...)
	}

	want := consoletest.ErrorBlock("PHP 8.4 is missing php.exe", "Repair PHP 8.4 with phpv install 8.4")
	if got := m.startedAs("composer.exe").run("--version"); got.code != 1 || got.stderr != want {
		t.Errorf("composer --version = exit %d, stderr %q, want exit 1 and %q", got.code, got.stderr, want)
	}
}

func TestDamaged_ACommandForEveryVersionGoesOnAndSaysWhichOneWaits(t *testing.T) {
	t.Parallel()

	m := damaged(t, "8.5")
	warning := "PHP 8.4 is missing php.exe, so it takes these settings once it is repaired."

	for _, args := range [][]string{
		{"ini", "set", "memory_limit", "1G"},
		{"ini", "set", "memory_limit", "1G"},
		{"ext", "enable", "gd"},
	} {
		assertShows(t, args, m.run(args...), 0, warning, "Repair PHP 8.4 with phpv install 8.4")
	}

	for _, args := range [][]string{{"ini", "list"}, {"ext", "list"}} {
		if got := m.run(args...); got.code != 0 {
			t.Errorf("phpv %v = exit %d, stderr %q, want exit 0", args, got.code, got.stderr)
		}
	}

	ini := m.iniOf(t, "8.5")
	if !strings.Contains(ini, "\nmemory_limit = 1G\n") || !strings.Contains(ini, "\nextension=php_gd.dll\n") {
		t.Errorf("the php.ini of 8.5 = %q, want memory_limit and gd", ini)
	}

	notice := `"notices":[{"code":"version_damaged","name":"","version":"8.4"}]`
	if got := m.run("ini", "set", "memory_limit", "1G", "--json"); !strings.Contains(strings.Join(strings.Fields(got.stdout), ""), notice) {
		t.Errorf("phpv ini set --json = %q, want %s", got.stdout, notice)
	}

	// phpv sync writes the settings of the active PHP, so no other one waits.
	args := []string{"sync"}
	if got := m.run(args...); got.code != 0 || strings.Contains(got.stdout+got.stderr, "8.4") {
		t.Errorf("phpv %v = exit %d, stdout %q, stderr %q, want exit 0 and nothing about 8.4", args, got.code, got.stdout, got.stderr)
	}
}

func TestDamaged_WithEveryVersionDamagedACommandAnswersAsWithNone(t *testing.T) {
	t.Parallel()

	m := damaged(t, "8.5")

	if err := os.Remove(filepath.Join(m.version("8.5"), "php.exe")); err != nil {
		t.Fatal(err)
	}

	none := newMachine(t, nil)

	for _, args := range [][]string{{"ext", "list"}, {"ini", "list"}} {
		got, want := m.run(args...), none.run(args...)
		if got.code != want.code || got.stderr != want.stderr {
			t.Errorf("phpv %v = exit %d, stderr %q, want what it answers without versions: exit %d, %q",
				args, got.code, got.stderr, want.code, want.stderr)
		}
	}

	args := []string{"ini", "set", "memory_limit", "1G"}
	assertShows(t, args, m.run(args...), 0, "Repair PHP 8.4 with phpv install 8.4", "Repair PHP 8.5 with phpv install 8.5")
}
