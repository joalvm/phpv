package versions

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// scene is the machine that a golden run of a command runs on.
type scene struct {
	service func() (*Service, error)

	// names maps what the output holds and changes with each run, like a
	// temporary folder, to the text that a golden file holds in its place.
	names map[string]string
}

// look is how a command shows in the terminal: in a language, with or
// without color.
type look struct {
	name  string
	lang  i18n.Lang
	color bool
}

// looks returns the three looks that a golden test reads: English with and
// without color, and Spanish without it. The color of a tone does not depend
// on the language.
func looks() []look {
	return []look{
		{name: "english", lang: i18n.English},
		{name: "english_color", lang: i18n.English, color: true},
		{name: "spanish", lang: "es"},
	}
}

// serverAddress matches the address of a fake server, whose port changes with
// each run.
func serverAddress() *regexp.Regexp {
	return regexp.MustCompile(`127\.0\.0\.1:\d+`)
}

// assertLooks runs phpv with args on a new scene in each look, and compares
// what it printed with the golden file of the look. The file holds stdout,
// and after a line that says so, stderr when it printed something and the
// exit code when it is not 0.
func assertLooks(t *testing.T, setup func(t *testing.T) scene, args ...string) {
	t.Helper()

	for _, l := range looks() {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()

			machine := setup(t)
			got := execute(t, l.lang, console.Options{Color: l.color, StderrColor: l.color}, machine.service, args...)

			assertGolden(t, printed(got, machine.names))
		})
	}
}

// printed returns what a run printed as a golden file holds it, with names
// in place of what changes with each run.
func printed(got commandRun, names map[string]string) string {
	var text strings.Builder

	text.WriteString(got.stdout)

	if got.stderr != "" {
		text.WriteString("--- stderr ---\n" + got.stderr)
	}

	if got.code != 0 {
		text.WriteString("--- exit code " + strconv.Itoa(got.code) + " ---\n")
	}

	result := serverAddress().ReplaceAllString(text.String(), "127.0.0.1:PORT")
	for what, name := range names {
		result = strings.ReplaceAll(result, what, name)
	}

	return result
}

// assertGolden compares got with testdata/<TestName>.golden, or rewrites the
// file when the tests run with -update. A subtest has its file in a folder
// that its test names.
func assertGolden(t *testing.T, got string) {
	t.Helper()

	name := filepath.Join("testdata", filepath.FromSlash(t.Name())+".golden")

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", name, err)
		}

		if err := os.WriteFile(name, []byte(got), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if got != string(want) {
		t.Errorf("output differs from %s\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

// withExtensions puts a DLL of each name in the ext folder of minor in the
// phpv folder of h, so the build of that version has them.
func withExtensions(t *testing.T, h home.Home, minor string, names ...string) {
	t.Helper()

	dir := filepath.Join(h.VersionsDir(), minor, "ext")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, name := range names {
		platformtest.WritePE(t, filepath.Join(dir, "php_"+name+".dll"), platformtest.PE{Exports: []string{"get_module"}})
	}
}
