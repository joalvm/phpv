package app_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/app"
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

func TestBarePhpv_ABrokenLayerShowsInTheExtensionsTabAsExtListSaysIt(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.breakLayer(t)

	want := m.run("ext", "list")
	if want.code != 1 || want.stderr == "" {
		t.Fatalf("phpv ext list with a broken layer = %+v, want exit 1 and its error", want)
	}

	s := m.openScreen(t, false)
	s.openExtensions()
	s.waitFor(strings.TrimSpace(want.stderr))

	if got := s.quit(); got.code != 0 || got.stderr != "" {
		t.Errorf("phpv with a broken layer = exit %d, stderr %q, want the screen open until ctrl+c, and nothing on stderr", got.code, got.stderr)
	}
}

func TestRoot_AloneWithoutTheTerminalsPrintsTheHelp(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.breakLayer(t)

	want := m.run()
	if want.code != 0 || !strings.Contains(want.stdout, "sync") {
		t.Fatalf("phpv = %+v, want its help, with the command sync, and exit 0", want)
	}

	tests := []struct {
		name string
		term terminals
		args []string
	}{
		{"stdin_is_not_a_terminal", terminals{stdout: true}, nil},
		{"stdout_is_not_a_terminal", terminals{stdin: true}, nil},
		{"neither_is_a_terminal", terminals{}, nil},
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

func TestBarePhpv_WithJSONOnTwoTerminalsGivesNoDataAndOpensNothing(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})

	got := m.runOn(both(), "--json")
	if got.code != 2 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "usage"`) {
		t.Errorf("phpv --json on two terminals = %+v, want the refusal of --json and exit 2", got)
	}
}
