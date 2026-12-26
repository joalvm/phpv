package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// writtenVersion is what the document of a writing command says of one
// version and its php.ini.
func writtenVersion(minor string) any {
	return map[string]any{"version": minor, "written": true, "error": nil}
}

// keptVersion is what the document says of a version whose php.ini could not
// be replaced.
func keptVersion(minor string) any {
	return map[string]any{"version": minor, "written": false, "error": map[string]any{
		"code":    "php_ini_not_renamed",
		"message": "The php.ini of PHP " + minor + " could not be replaced, so it keeps its old content",
		"hint":    "Your settings already hold the change. Close the programs that use that PHP, then run the same command again to write the php.ini",
	}}
}

// documentVersions returns, of the one document that got printed, what it
// says of each version. holder is the key of the object that holds versions,
// or "" for the document itself. It fails unless got printed one document on
// stdout and nothing on stderr.
func documentVersions(t *testing.T, got run, holder string) []any {
	t.Helper()

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.stderr != "" {
		t.Fatalf("stdout %q, stderr %q: want one document and nothing on stderr: %v", got.stdout, got.stderr, err)
	}

	if holder != "" {
		document, _ = document[holder].(map[string]any)
	}

	versions, _ := document["versions"].([]any)
	said := make([]any, 0, len(versions))

	for _, version := range versions {
		fields, _ := version.(map[string]any)
		said = append(said, map[string]any{"version": fields["version"], "written": fields["written"], "error": fields["error"]})
	}

	return said
}

// writingCase is a command that writes the php.ini of 8.4 and 8.5, and what
// makes the machine ready for it.
type writingCase struct {
	name    string
	args    []string
	prepare func(t *testing.T, m machine) machine
}

func writingCases() []writingCase {
	after := func(args ...string) func(*testing.T, machine) machine {
		return func(t *testing.T, m machine) machine {
			t.Helper()
			m.succeed(t, args...)

			return m
		}
	}
	asItIs := func(_ *testing.T, m machine) machine { return m }

	return []writingCase{
		{name: "ext_enable", args: []string{"ext", "enable", "gd"}, prepare: asItIs},
		{name: "ext_disable", args: []string{"ext", "disable", "gd"}, prepare: after("ext", "enable", "gd")},
		{name: "ini_set", args: []string{"ini", "set", "memory_limit", "512M"}, prepare: asItIs},
		{name: "ini_unset", args: []string{"ini", "unset", "memory_limit"}, prepare: after("ini", "set", "memory_limit", "512M")},
		{name: "ini_edit", args: []string{"ini", "edit"}, prepare: func(t *testing.T, m machine) machine {
			t.Helper()

			return m.withEditor(platformtest.NewFakeEditor(t, "[settings]\nmemory_limit = \"512M\"\n"))
		}},
		{name: "ini_import", args: []string{"ini", "import"}, prepare: func(t *testing.T, m machine) machine {
			t.Helper()

			for _, minor := range []string{"8.4", "8.5"} {
				m.appendIni(t, minor, "post_max_size = 20M\n")
			}

			return m
		}},
	}
}

// appendIni edits the php.ini of minor by hand, adding line at its end.
func (m machine) appendIni(t *testing.T, minor, line string) {
	t.Helper()

	path := filepath.Join(m.version(minor), "php.ini")
	if err := os.WriteFile(path, []byte(m.iniOf(t, minor)+line), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWriting_TheDocumentSaysWhichVersionKeptItsPHPIni(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		held []string
		want []any
	}{
		"one_held":  {held: []string{"8.5"}, want: []any{writtenVersion("8.4"), keptVersion("8.5")}},
		"both_held": {held: []string{"8.4", "8.5"}, want: []any{keptVersion("8.4"), keptVersion("8.5")}},
	}

	for _, command := range writingCases() {
		for name, tc := range tests {
			t.Run(command.name+"/"+name, func(t *testing.T) {
				t.Parallel()

				assertKept(t, command, tc.held, tc.want)
			})
		}
	}
}

func TestWriting_PhpvSyncOnlyNeedsThePHPIniOfTheActivePHP(t *testing.T) {
	t.Parallel()

	sync := writingCase{name: "sync", args: []string{"sync"}, prepare: func(t *testing.T, m machine) machine {
		t.Helper()
		m.writeProject(t, map[string]string{"composer.json": `{"name": "acme/app", "require": {"ext-gd": "*"}}`})

		return m
	}}

	// The active PHP is 8.4: a php.ini of 8.5 that something holds is not one
	// that phpv sync writes.
	assertKept(t, sync, []string{"8.4", "8.5"}, []any{keptVersion("8.4")})
}

// assertKept runs command with --json while the php.ini of held is held
// open, fails unless it exits 1 saying want of its versions, and runs it
// again once nothing holds them, which must finish the job.
func assertKept(t *testing.T, command writingCase, held []string, want []any) {
	t.Helper()

	m := command.prepare(t, extMachine(t))
	args := append(slices.Clone(command.args), "--json")

	var releases []func()
	for _, minor := range held {
		releases = append(releases, platformtest.HoldOpen(t, filepath.Join(m.version(minor), "php.ini")))
	}

	got := m.run(args...)
	if diff := cmp.Diff(want, documentVersions(t, got, "")); got.code != 1 || diff != "" {
		t.Errorf("phpv %v = exit %d, want exit 1; versions (-want +got):\n%s", args, got.code, diff)
	}

	for _, release := range releases {
		release()
	}

	if again := m.run(args...); again.code != 0 {
		t.Errorf("phpv %v once nothing holds the php.ini = %+v, want exit 0", args, again)
	}
}

func TestWriting_AnErrorBeforeTheFirstWriteIsStillTheErrorDocumentAlone(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	phpexectest.CannotLoad(t, m.version("8.5"), "gd")
	before := m.iniOf(t, "8.4")

	got := m.run("ext", "enable", "gd", "--json")

	if got.code != 1 || !strings.Contains(got.stdout, "php_startup_failed") || strings.Contains(got.stdout, "versions\"") {
		t.Errorf("phpv ext enable gd that PHP 8.5 cannot load = %+v, want exit 1 and the error document alone", got)
	}

	if after := m.iniOf(t, "8.4"); after != before {
		t.Errorf("the php.ini of 8.4 = %q, want it as it was: %q", after, before)
	}
}

func TestSetup_TheDocumentOfAMigrationSaysWhichVersionKeptItsPHPIni(t *testing.T) {
	t.Parallel()

	m := powerShellMachine(t)
	platformtest.HoldOpen(t, filepath.Join(m.version("8.5"), "php.ini"))

	got := m.run("setup", "--json")

	want := []any{writtenVersion("8.4"), keptVersion("8.5")}
	if diff := cmp.Diff(want, documentVersions(t, got, "migration")); got.code != 1 || diff != "" {
		t.Errorf("phpv setup --json = exit %d, want exit 1; versions (-want +got):\n%s", got.code, diff)
	}

	if !strings.Contains(got.stdout, `"deleted": []`) || m.broadcasts.Load() == 0 {
		t.Errorf("phpv setup --json = %s, want no launcher deleted and the earlier change announced", got.stdout)
	}
}
