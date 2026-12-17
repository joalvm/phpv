package app_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// terminals says which of its streams phpv finds attached to a terminal.
type terminals struct {
	stdin  bool
	stdout bool
}

// both returns the streams of a run with a terminal on stdin and on
// stdout.
func both() terminals {
	return terminals{stdin: true, stdout: true}
}

// runOn runs phpv with args on the machine, with the streams of the
// terminals that term says. Its stdin holds nothing, so a screen that
// opens has no key to read.
func (m machine) runOn(term terminals, args ...string) run {
	env := map[string]string{"PHPV_HOME": m.root, "PATH": m.path, "PHPV_LANG": m.lang}
	maps.Copy(env, m.env)

	return runDeps(app.Deps{
		Args:             args,
		Stdin:            strings.NewReader(""),
		StdinIsTerminal:  term.stdin,
		StdoutIsTerminal: term.stdout,
		Getenv:           func(name string) string { return env[name] },
		ProductVersion:   readPatch,
		Getwd:            func() (string, error) { return m.project, nil },
	})
}

// breakLayer makes the global layer of the machine a file that breaks the
// layer format, so reading the layers fails.
func (m machine) breakLayer(t *testing.T) {
	t.Helper()

	dir := filepath.Join(m.root, "config")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "global.toml"), []byte("[settings\n"), 0o600); err != nil {
		t.Fatalf("break the global layer: %v", err)
	}
}

func TestConfig_WithoutATerminalStopsWithNoTerminal(t *testing.T) {
	t.Parallel()

	var (
		english = consoletest.ErrorBlock("phpv config needs a terminal on its input and its output, and no --json", "Run phpv ext list or phpv ini list to read the same tables")
		spanish = consoletest.ErrorBlock("phpv config necesita una terminal en su entrada y en su salida, y no --json", "Ejecuta phpv ext list o phpv ini list para leer las mismas tablas")
	)

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})

	tests := []struct {
		name string
		term terminals
		lang string
		want string
	}{
		{"stdin_is_not_a_terminal", terminals{stdout: true}, "en", english},
		{"stdout_is_not_a_terminal", terminals{stdin: true}, "en", english},
		{"neither_is_a_terminal", terminals{}, "en", english},
		{"in_spanish", terminals{}, "es", spanish},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, []string{"config"}, m.in(test.lang).runOn(test.term, "config"), failed(1, test.want))
		})
	}
}

func TestConfig_WithJSONStopsWithNoTerminalAsADocument(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})

	assertJSON(t, m, []string{"config"}, 1, errorJSON("no_terminal",
		"phpv config needs a terminal on its input and its output, and no --json",
		"Run phpv ext list or phpv ini list to read the same tables"))

	got := m.runOn(both(), "config", "--json")
	if got.code != 1 || !strings.Contains(got.stdout, `"no_terminal"`) || got.stderr != "" {
		t.Errorf("phpv config --json on two terminals = %+v, want exit 1 and the no_terminal document", got)
	}
}

func TestConfig_ABrokenLayerEndsTheScreenAndPrintsAsExtListDoes(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.breakLayer(t)

	want := m.run("ext", "list")
	if want.code != 1 || want.stderr == "" {
		t.Fatalf("phpv ext list with a broken layer = %+v, want exit 1 and its error", want)
	}

	for _, args := range [][]string{{"config"}, {"config", "--force"}, nil} {
		got := m.runOn(both(), args...)
		if got.code != want.code || got.stderr != want.stderr {
			t.Errorf("phpv %v on two terminals = exit %d, stderr %q, want exit %d and stderr %q", args, got.code, got.stderr, want.code, want.stderr)
		}
	}
}

func TestRoot_AloneWithoutTheTerminalsPrintsTheHelp(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.breakLayer(t)

	want := m.run()
	if want.code != 0 || !strings.Contains(want.stdout, "config") {
		t.Fatalf("phpv = %+v, want its help, with the command config, and exit 0", want)
	}

	tests := []struct {
		name string
		term terminals
		args []string
	}{
		{"stdin_is_not_a_terminal", terminals{stdout: true}, nil},
		{"stdout_is_not_a_terminal", terminals{stdin: true}, nil},
		{"neither_is_a_terminal", terminals{}, nil},
		{"with_json", both(), []string{"--json"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := m.runOn(test.term, test.args...); got != want {
				t.Errorf("phpv %v = %+v, want the help %+v", test.args, got, want)
			}
		})
	}
}

func TestConfig_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "config", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv config --help = exit %d, stderr %q, want exit 0 and no stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestConfig_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "config", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv config --help = exit %d, stderr %q, want exit 0 and no stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestConfig_TakesNoArgument(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)

	got := m.runOn(both(), "config", "ext")
	if got.code != 2 || !strings.Contains(got.stderr, `phpv config has no command "ext"`) {
		t.Errorf("phpv config ext = %+v, want a usage error, exit 2, for the command ext", got)
	}
}
