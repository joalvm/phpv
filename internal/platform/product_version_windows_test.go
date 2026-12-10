package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestReadProductVersion_CmdHasADottedVersion(t *testing.T) {
	t.Parallel()

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	path := filepath.Join(dir, "cmd.exe")
	dotted := regexp.MustCompile(`^\d+(\.\d+)+$`)

	if got, err := ReadProductVersion(path); err != nil || !dotted.MatchString(got) {
		t.Errorf("ReadProductVersion(%q) = %q, %v, want a dotted version like 10.0.26100.1", path, got, err)
	}
}

func TestReadProductVersion_FileWithoutVersionResourceIsAnError(t *testing.T) {
	t.Parallel()

	// The go tool builds the test binary without a version resource.
	path, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}

	if got, err := ReadProductVersion(path); err == nil {
		t.Errorf("ReadProductVersion(%q) = %q, want an error", path, got)
	}
}

func TestReadProductVersion_MissingFileMatchesErrNotExist(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.exe")

	if _, err := ReadProductVersion(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadProductVersion(%q) error = %v, want one that matches fs.ErrNotExist", path, err)
	}
}
