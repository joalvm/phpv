package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadOriginalFilename_CmdNamesItself(t *testing.T) {
	t.Parallel()

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	path := filepath.Join(dir, "cmd.exe")

	// The resource of a program of Windows answers from its language file,
	// like Cmd.Exe.MUI, so only the start of the name is fixed.
	if got, err := ReadOriginalFilename(path); err != nil || !strings.HasPrefix(strings.ToLower(got), "cmd.exe") {
		t.Errorf("ReadOriginalFilename(%q) = %q, %v, want a name that starts with cmd.exe", path, got, err)
	}
}

func TestReadOriginalFilename_FileWithoutTheNameIsAnError(t *testing.T) {
	t.Parallel()

	text := filepath.Join(t.TempDir(), "vc_redist.x64.exe")
	if err := os.WriteFile(text, []byte("not a program"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The go tool builds the test binary without a version resource.
	binary, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}

	for name, path := range map[string]string{"text_file": text, "no_version_resource": binary} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got, err := ReadOriginalFilename(path); err == nil {
				t.Errorf("ReadOriginalFilename(%q) = %q, want an error", path, got)
			}
		})
	}
}

func TestReadOriginalFilename_ResourceWithoutThatStringIsAnError(t *testing.T) {
	t.Parallel()

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	path := filepath.Join(dir, "cmd.exe")

	if got, err := readVersionString(path, "NoSuchString"); err == nil {
		t.Errorf("readVersionString(%q, NoSuchString) = %q, want an error", path, got)
	}
}

func TestReadOriginalFilename_MissingFileMatchesErrNotExist(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vc_redist.x64.exe")

	if _, err := ReadOriginalFilename(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadOriginalFilename(%q) error = %v, want one that matches fs.ErrNotExist", path, err)
	}
}

func TestReadOriginalFilename_ReadsAHeldFile(t *testing.T) {
	t.Parallel()

	path := copyOfCmd(t)

	held, err := HoldFile(path)
	if err != nil {
		t.Fatalf("HoldFile(%q) error = %v", path, err)
	}

	t.Cleanup(func() { _ = held.Close() })

	if got, err := ReadOriginalFilename(path); err != nil || !strings.HasPrefix(strings.ToLower(got), "cmd.exe") {
		t.Errorf("ReadOriginalFilename(%q) of a held file = %q, %v, want a name that starts with cmd.exe", path, got, err)
	}
}
