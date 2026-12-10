package main

import (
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
