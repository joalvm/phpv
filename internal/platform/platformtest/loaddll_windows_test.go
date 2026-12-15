package platformtest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestLoadDLL_LetsItsFolderMoveAndKeepsTheDLLUntilReleased(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	before, after := filepath.Join(root, "before"), filepath.Join(root, "after")

	if err := os.Mkdir(before, 0o700); err != nil {
		t.Fatal(err)
	}

	release := LoadDLL(t, filepath.Join(before, "php8ts.dll"))

	if err := os.Rename(before, after); err != nil {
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
