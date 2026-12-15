package platform

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// copyOfCmd copies the cmd.exe of the system folder into a folder of its own
// in t.TempDir(), a program that starts and holds no other file of the test,
// and returns its path.
func copyOfCmd(t *testing.T) string {
	t.Helper()

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	content, err := os.ReadFile(filepath.Join(dir, "cmd.exe"))
	if err != nil {
		t.Fatalf("read cmd.exe: %v", err)
	}

	folder := filepath.Join(t.TempDir(), "installer")
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(folder, "cmd.exe")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

// heldChange is a change that Windows refuses for a file that is held, and
// allows once it is released.
type heldChange struct {
	name string
	do   func(path string) error
}

func heldChanges() []heldChange {
	return []heldChange{
		{name: "open_for_writing", do: func(path string) error {
			file, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				return err
			}

			return file.Close()
		}},
		{name: "delete", do: os.Remove},
		{name: "rename", do: func(path string) error { return os.Rename(path, path+".old") }},
		{name: "rename_the_folder", do: func(path string) error {
			folder := filepath.Dir(path)

			return os.Rename(folder, folder+".old")
		}},
	}
}

func TestHoldFile_RefusesEveryChangeUntilTheRelease(t *testing.T) {
	t.Parallel()

	for _, change := range heldChanges() {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()

			path := copyOfCmd(t)

			held, err := HoldFile(path)
			if err != nil {
				t.Fatalf("HoldFile(%q) error = %v", path, err)
			}

			if err := change.do(path); !IsBusy(err) {
				t.Errorf("%s of %q while held error = %v, want one that Windows gives for a busy file", change.name, path, err)
			}

			if err := held.Close(); err != nil {
				t.Fatalf("release %q: %v", path, err)
			}

			if err := change.do(path); err != nil {
				t.Errorf("%s of %q after the release error = %v, want nil", change.name, path, err)
			}
		})
	}
}

func TestHoldFile_AHeldProgramReadsAndStarts(t *testing.T) {
	t.Parallel()

	path := copyOfCmd(t)

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	held, err := HoldFile(path)
	if err != nil {
		t.Fatalf("HoldFile(%q) error = %v", path, err)
	}

	t.Cleanup(func() { _ = held.Close() })

	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
		t.Errorf("read %q while held = %d bytes, %v, want its %d bytes", path, len(got), err, len(want))
	}

	for _, code := range []int{0, 7} {
		err := exec.CommandContext(t.Context(), path, "/d", "/c", "exit", strconv.Itoa(code)).Run()

		if got := exitCodeOf(err); got != code {
			t.Errorf("start %q held with exit %d = exit code %d (%v), want %d", path, code, got, err, code)
		}
	}
}

// exitCodeOf returns the exit code of a run that ended, 0 for no error, and
// -1 for an error that is no exit code.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}

	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}

	return -1
}

func TestHoldFile_AHeldFileStillPassesTheSignatureCheck(t *testing.T) {
	t.Parallel()

	content, err := os.ReadFile(microsoftSigned(t))
	if err != nil {
		t.Fatal(err)
	}

	// A copy keeps the signature that the file carries, and can be held.
	path := filepath.Join(t.TempDir(), "vc_redist.x64.exe")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	held, err := HoldFile(path)
	if err != nil {
		t.Fatalf("HoldFile(%q) error = %v", path, err)
	}

	t.Cleanup(func() { _ = held.Close() })

	if err := VerifySignature(path, "Microsoft Corporation"); err != nil {
		t.Errorf("VerifySignature(%q, Microsoft Corporation) of a held file = %v, want nil", path, err)
	}
}

func TestHoldFile_ARunAsAdministratorStartsAHeldProgram(t *testing.T) {
	t.Parallel()
	skipUnlessElevated(t)

	path := copyOfCmd(t)

	held, err := HoldFile(path)
	if err != nil {
		t.Fatalf("HoldFile(%q) error = %v", path, err)
	}

	t.Cleanup(func() { _ = held.Close() })

	for _, code := range []int{0, 1638} {
		args := []string{"/d", "/c", "exit", strconv.Itoa(code)}

		if got, err := RunElevated(path, args); err != nil || got != code {
			t.Errorf("RunElevated(%q, %q) held = %d, %v, want %d", path, args, got, err, code)
		}
	}
}

func TestHoldFile_MissingFileMatchesErrNotExist(t *testing.T) {
	t.Parallel()

	for name, path := range map[string]string{
		"missing_file":   filepath.Join(t.TempDir(), "vc_redist.x64.exe"),
		"missing_folder": filepath.Join(t.TempDir(), "gone", "vc_redist.x64.exe"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if held, err := HoldFile(path); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("HoldFile(%q) = %v, %v, want an error that matches fs.ErrNotExist", path, held, err)
			}
		})
	}
}

func TestHoldFile_AFileOpenForWritingCannotBeHeld(t *testing.T) {
	t.Parallel()

	path := copyOfCmd(t)

	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = writer.Close() })

	if held, err := HoldFile(path); err == nil || !IsBusy(err) {
		t.Errorf("HoldFile(%q) while another handle writes = %v, %v, want a sharing violation", path, held, err)
	}
}
