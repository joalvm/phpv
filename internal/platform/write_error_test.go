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

// readOnlyHandle returns a file that the system refuses to write, as it
// refuses a disk with no space left, since its handle is for reading only.
func readOnlyHandle(t *testing.T) *os.File {
	t.Helper()

	path := filepath.Join(t.TempDir(), "php.zip")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	return file
}

func TestStoreFile_TellsAFileThatCannotBeWrittenFromASourceThatFails(t *testing.T) {
	t.Parallel()

	for name, write := range map[string]func(*os.File) error{
		"store": func(file *os.File) error { return StoreFile(file, strings.NewReader("a build")) },
		"fill":  func(file *os.File) error { return fillFile(file, strings.NewReader("a build")) },
	} {
		file := readOnlyHandle(t)

		err := write(file)

		failure, ok := errors.AsType[*WriteError](err)
		if !ok || failure.Path != file.Name() || failure.Err == nil {
			t.Errorf("%s of a file that cannot be written = %v, want a *WriteError of %s", name, err, file.Name())
		}

		if err := file.Close(); !errors.Is(err, os.ErrClosed) {
			t.Errorf("close of the file after %s = %v, want it closed already", name, err)
		}
	}

	file, err := os.Create(filepath.Join(t.TempDir(), "php.zip"))
	if err != nil {
		t.Fatal(err)
	}

	broken := errors.New("the connection was lost")

	err = StoreFile(file, iotest.ErrReader(broken))
	if _, ok := errors.AsType[*WriteError](err); ok || !errors.Is(err, broken) {
		t.Errorf("StoreFile with a source that fails = %v, want its error and no *WriteError", err)
	}
}

func TestCreateFile_AFileThatCannotBeCreatedIsAWriteError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "missing", "phpv.exe")

	for name, create := range map[string]func() error{
		"CreateFile":       func() error { return CreateFile(path, 0o700, strings.NewReader("a program")) },
		"CreateStoredFile": func() error { return CreateStoredFile(path, 0o700, strings.NewReader("a program")) },
	} {
		err := create()

		failure, ok := errors.AsType[*WriteError](err)
		if !ok || failure.Path != path || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s(%s) in a missing folder = %v, want a *WriteError of it that matches fs.ErrNotExist", name, path, err)
		}
	}
}

func TestCreateStoredFile_WritesAllOfSrc(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "phpv.exe")
	want := strings.Repeat("a program ", 10_000)

	if err := CreateStoredFile(path, 0o755, strings.NewReader(want)); err != nil {
		t.Fatalf("CreateStoredFile(%s) error = %v", path, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("CreateStoredFile(%s) wrote %d bytes, %v, want the %d bytes of src", path, len(got), err, len(want))
	}
}
