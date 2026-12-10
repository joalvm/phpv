package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
)

// buildPhpv builds the binary into a temporary folder: the only way to
// test what crosses os.Exit.
func buildPhpv(t *testing.T) string {
	t.Helper()

	bin := filepath.Join(t.TempDir(), "phpv.exe")

	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	return bin
}

func TestMain_VersionExitsZero(t *testing.T) {
	t.Parallel()

	bin := buildPhpv(t)

	out, err := exec.CommandContext(t.Context(), bin, "--version").Output()
	if err != nil {
		t.Fatalf("phpv --version: %v", err)
	}

	if len(out) == 0 {
		t.Errorf("phpv --version printed nothing, want its version")
	}
}

func TestMain_BadUsageExitsTwo(t *testing.T) {
	t.Parallel()

	bin := buildPhpv(t)

	err := exec.CommandContext(t.Context(), bin, "--bogus").Run()

	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exitErr.ExitCode() != 2 {
		t.Errorf("phpv --bogus error = %v, want exit code 2", err)
	}
}
