package app_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestMain(m *testing.M) {
	// The fake editor of the tests of phpv ini edit is this binary, started
	// again.
	platformtest.RunIfFakeEditor()

	// teatest, which the real tests of the screen import, declares the same
	// flag.
	if flag.Lookup("update") == nil {
		flag.Bool("update", false, "rewrite the golden files of the tests")
	}

	m.Run()
}

// run is one in-process run of phpv.
type run struct {
	stdout string
	stderr string
	code   int
}

// runPhpv runs phpv with args, the environment in env and no UI
// language, so the language comes from env alone.
func runPhpv(t *testing.T, env map[string]string, args ...string) run {
	t.Helper()

	return runDeps(app.Deps{Args: args, Getenv: func(name string) string { return env[name] }})
}

// stepTime is how long the clock of a test says each step of a command took.
const stepTime = 100 * time.Millisecond

// steppingClock returns a clock that moves stepTime forward at each call, so
// the times that a command prints do not depend on the machine.
func steppingClock() func() time.Time {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	return func() time.Time {
		now = now.Add(stepTime)

		return now
	}
}

// runDeps runs phpv once with deps, and catches what it prints. A run with no
// clock gets steppingClock.
func runDeps(deps app.Deps) run {
	var stdout, stderr bytes.Buffer

	deps.Stdout = &stdout
	deps.Stderr = &stderr

	if deps.Now == nil {
		deps.Now = steppingClock()
	}
	code := app.Run(deps)

	return run{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func spanish() map[string]string {
	return map[string]string{"PHPV_LANG": "es"}
}

func TestRun_ChoosesTheLanguageFromDeps(t *testing.T) {
	t.Parallel()

	english := runPhpv(t, nil)
	fromUI := app.Run(app.Deps{
		Stdout:     &bytes.Buffer{},
		Stderr:     &bytes.Buffer{},
		Getenv:     func(string) string { return "" },
		UILanguage: "es-ES",
	})
	spanishRun := runPhpv(t, spanish())

	if english.stdout == spanishRun.stdout {
		t.Errorf("phpv with PHPV_LANG=es printed the same help as without it")
	}

	if fromUI != 0 {
		t.Errorf("phpv with a Spanish UI language exit = %d, want 0", fromUI)
	}
}

func TestRun_NilArgumentsNeverReadTheProcess(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	code := app.Run(app.Deps{Stdout: &stdout, Stderr: &stderr, Getenv: func(string) string { return "" }})

	if code != 0 || stderr.Len() != 0 || stdout.Len() == 0 {
		t.Errorf("Run(nil Args) = exit %d, stderr %q, stdout %d bytes, want the help and exit 0", code, stderr.String(), stdout.Len())
	}
}

// assertGolden compares got with testdata/<TestName>.golden, and rewrites
// the file instead when the tests run with -update. A subtest has its file
// in the folder of its test.
func assertGolden(t *testing.T, got string) {
	t.Helper()

	name := filepath.Join("testdata", t.Name()+".golden")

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
