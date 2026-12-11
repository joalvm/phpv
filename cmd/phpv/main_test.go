package main

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain_ExitCodes builds phpv once into a temporary folder, the only
// way to test what crosses os.Exit, and runs each case on that binary.
func TestMain_ExitCodes(t *testing.T) {
	t.Parallel()

	bin := filepath.Join(t.TempDir(), "phpv.exe")

	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	t.Run("version_exits_zero", func(t *testing.T) {
		t.Parallel()

		out, err := exec.CommandContext(t.Context(), bin, "--version").Output()
		if err != nil {
			t.Fatalf("phpv --version: %v", err)
		}

		if len(out) == 0 {
			t.Errorf("phpv --version printed nothing, want its version")
		}
	})

	t.Run("bad_usage_exits_two", func(t *testing.T) {
		t.Parallel()

		err := exec.CommandContext(t.Context(), bin, "--bogus").Run()

		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exitErr.ExitCode() != 2 {
			t.Errorf("phpv --bogus error = %v, want exit code 2", err)
		}
	})

	t.Run("piped_stdout_prints_no_color", func(t *testing.T) {
		t.Parallel()

		cmd := exec.CommandContext(t.Context(), bin, "ext", "list")
		cmd.Env = append(cmd.Environ(), "PHPV_HOME="+t.TempDir(), "PHPV_LANG=en", "NO_COLOR=")

		var stdout bytes.Buffer

		cmd.Stdout = &stdout

		if err := cmd.Run(); err != nil {
			t.Fatalf("phpv ext list: %v", err)
		}

		if got := stdout.String(); got != "extension  global\n" || strings.Contains(got, "\x1b") {
			t.Errorf("phpv ext list piped = %q, want the header with no escape byte", got)
		}
	})
}
