package phpexectest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefuse_MakesOneFakePHPExitWhereAnotherRuns(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	plain, refusing := t.TempDir(), t.TempDir()

	for _, folder := range []string{plain, refusing} {
		if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
			t.Fatalf("link the fake PHP into %s: %v", folder, err)
		}
	}

	Refuse(t, refusing, 3221225781, "first line", "second line")

	run := func(folder string) (string, int) {
		cmd := exec.CommandContext(t.Context(), filepath.Join(folder, filepath.Base(fake)), "-n", "-m")

		var stderr strings.Builder

		cmd.Stderr = &stderr

		err := cmd.Run()
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return stderr.String(), exit.ExitCode()
		}

		if err != nil {
			t.Fatalf("php -n -m in %s: %v", folder, err)
		}

		return stderr.String(), 0
	}

	if stderr, code := run(refusing); stderr != "first line\nsecond line\n" || code != 3221225781 {
		t.Errorf("php -n -m after Refuse = stderr %q, exit %d; want the two lines and exit 3221225781", stderr, code)
	}

	if stderr, code := run(plain); stderr != "" || code != 0 {
		t.Errorf("php -n -m of a fake with no Refuse = stderr %q, exit %d; want it to run", stderr, code)
	}
}

func TestRefuse_WithNoLineExitsPrintingNothing(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	folder := t.TempDir()

	if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", folder, err)
	}

	Refuse(t, folder, 7)

	out, err := exec.CommandContext(t.Context(), filepath.Join(folder, filepath.Base(fake)), "--ini").CombinedOutput()

	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != 7 || len(out) != 0 {
		t.Errorf("php --ini after Refuse with no line = %q, %v; want no output and exit 7", out, err)
	}
}
