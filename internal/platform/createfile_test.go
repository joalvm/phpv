package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestCreateFile_WritesAllOfSrcIntoANewFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.exe")
	want := strings.Repeat("a program ", 10_000)

	if err := CreateFile(path, 0o755, strings.NewReader(want)); err != nil {
		t.Fatalf("CreateFile(%s) error = %v", path, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("CreateFile(%s) wrote %d bytes, %v, want the %d bytes of src", path, len(got), err, len(want))
	}
}

func TestCreateFile_RefusesAFileThatIsAlreadyThere(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.exe")
	if err := os.WriteFile(path, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := CreateFile(path, 0o755, strings.NewReader("second"))
	if !errors.Is(err, fs.ErrExist) {
		t.Errorf("CreateFile(%s) over a file = %v, want an error that matches fs.ErrExist", path, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "first" {
		t.Errorf("the file after CreateFile refused it = %q, %v, want %q", got, err, "first")
	}
}

func TestCreateFile_ReportsAFolderThatIsMissing(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "missing", "php.exe")

	if err := CreateFile(path, 0o755, strings.NewReader("a program")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("CreateFile(%s) = %v, want an error that matches fs.ErrNotExist", path, err)
	}
}

func TestCreateFile_ReportsASourceThatFailsAndClosesTheFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.exe")
	broken := errors.New("the zip is damaged")

	if err := CreateFile(path, 0o755, iotest.ErrReader(broken)); !errors.Is(err, broken) {
		t.Errorf("CreateFile(%s) with a source that fails = %v, want an error that matches %v", path, err, broken)
	}

	// Windows refuses to remove a file that is still open.
	if err := os.Remove(path); err != nil {
		t.Errorf("remove the file that CreateFile left after the source failed: %v", err)
	}
}
