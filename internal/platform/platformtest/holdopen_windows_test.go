package platformtest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
)

func writeHeldFile(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestHoldOpen_RefusesARenameAndADeleteButLetsOthersReadAndWrite(t *testing.T) {
	t.Parallel()

	path := writeHeldFile(t, "php.exe")
	HoldOpen(t, path)

	if err := os.Rename(path, path+"-renamed"); !platform.IsBusy(err) {
		t.Errorf("rename a held file = %v, want a busy error", err)
	}

	if err := os.Remove(path); !platform.IsBusy(err) {
		t.Errorf("delete a held file = %v, want a busy error", err)
	}

	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Errorf("write a held file = %v, want nil: the hold shares writes", err)
	}

	if data, err := os.ReadFile(path); err != nil || string(data) != "changed" {
		t.Errorf("read a held file = %q, %v, want what was written", data, err)
	}
}

func TestHoldOpen_LetsGoOfTheFileWhenReleased(t *testing.T) {
	t.Parallel()

	path := writeHeldFile(t, "php.exe")
	release := HoldOpen(t, path)

	release()

	if err := os.Rename(path, path+"-renamed"); err != nil {
		t.Errorf("rename a file once released = %v, want nil", err)
	}
}

func TestHoldOpen_ALateSecondReleaseKeepsAnotherHold(t *testing.T) {
	t.Parallel()

	first := writeHeldFile(t, "first.exe")
	second := writeHeldFile(t, "second.exe")

	release := HoldOpen(t, first)
	release()

	// Windows may give the next handle the number of the closed one. A
	// release that closed it again would close this hold.
	HoldOpen(t, second)
	release()

	if err := os.Rename(second, second+"-renamed"); !platform.IsBusy(err) {
		t.Errorf("rename a file held after a second release of another hold = %v, want a busy error", err)
	}
}
