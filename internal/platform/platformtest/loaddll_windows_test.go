package platformtest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/platform"
)

func TestLoadDLL_LetsItsFolderMoveAndKeepsTheDLLUntilReleased(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	before, after := filepath.Join(root, "before"), filepath.Join(root, "after")

	if err := os.Mkdir(before, 0o700); err != nil {
		t.Fatal(err)
	}

	release := LoadDLL(t, filepath.Join(before, "php8ts.dll"))

	// For a few milliseconds after the DLL loads, Windows may refuse this
	// rename as busy, as it does while an antivirus scans a new file. The
	// busy wait of a command covers that, so a refusal that outlasts it is
	// the failure.
	if err := platform.RenameWithin(before, after, platform.BusyWait); err != nil {
		t.Fatalf("rename the folder of a loaded DLL = %v, want nil", err)
	}

	dll := filepath.Join(after, "php8ts.dll")
	if err := os.Remove(dll); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("delete a loaded DLL = %v, want access denied", err)
	}

	release()

	if err := os.Remove(dll); err != nil {
		t.Errorf("delete the DLL once it is let go = %v, want nil", err)
	}
}
