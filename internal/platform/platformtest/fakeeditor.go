package platformtest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeEditorArg is the first argument that makes the test binary run as a
// text editor. The folder of the fake editor and the file to edit follow.
const fakeEditorArg = "--phpv-fake-editor"

// Keep as the content of a round leaves the file as the fake editor found
// it, like a user who closes the editor without a change.
const Keep = "\x00keep"

// editorWait bounds a wait for the fake editor or for the test that holds
// it: it runs out only when the other side never comes, which fails the
// test.
const editorWait = 30 * time.Second

// RunIfFakeEditor runs the test binary as a fake editor when its arguments
// ask for one, and exits; otherwise it returns. TestMain of every package
// that uses a FakeEditor calls it first, before the flags are read, since
// a fake editor is the test binary started again.
func RunIfFakeEditor() {
	if len(os.Args) == 4 && os.Args[1] == fakeEditorArg {
		os.Exit(runFakeEditor(os.Args[2], os.Args[3]))
	}
}

// FakeEditor is a text editor that writes the content it is given into the
// file it opens, a round after a round, and keeps what it saw. It is the
// test binary run as a program, so no editor of the machine runs.
type FakeEditor struct {
	dir string
}

// NewFakeEditor returns a fake editor whose first run writes rounds[0]
// into the file it gets, the second rounds[1], and so on. A round that is
// Keep, and every run past the last round, leaves the file as it was. When
// the test ends, it removes the copies that phpv ini edit kept.
func NewFakeEditor(tb testing.TB, rounds ...string) FakeEditor {
	tb.Helper()

	dir := tb.TempDir()

	for i, content := range rounds {
		if content == Keep {
			continue
		}

		if err := os.WriteFile(filepath.Join(dir, "round-"+strconv.Itoa(i+1)), []byte(content), 0o600); err != nil {
			tb.Fatalf("write the content of round %d of the fake editor: %v", i+1, err)
		}
	}

	editor := FakeEditor{dir: dir}
	tb.Cleanup(func() { editor.removeKeptCopies(tb) })

	return editor
}

// keptCopyPrefix starts the name of the folder that phpv ini edit makes for
// its copy, in the system's temporary folder. phpv leaves it there when an
// error stops an edit.
const keptCopyPrefix = "phpv-edit-"

// removeKeptCopies removes the folders of the copies that the fake editor
// opened and that phpv ini edit kept.
func (e FakeEditor) removeKeptCopies(tb testing.TB) {
	tb.Helper()

	for run := 1; run <= e.Runs(); run++ {
		path, err := os.ReadFile(filepath.Join(e.dir, "path-"+strconv.Itoa(run)))
		if err != nil {
			continue
		}

		folder := filepath.Dir(string(path))
		if !strings.HasPrefix(filepath.Base(folder), keptCopyPrefix) {
			continue
		}

		if err := os.RemoveAll(folder); err != nil {
			tb.Errorf("remove the copy that phpv ini edit kept: %v", err)
		}
	}
}

// Command returns the value of EDITOR that runs the fake editor: the test
// binary, with the arguments that make it one. On Windows each word with a
// space is in double quotes; elsewhere a path with a space would split.
func (e FakeEditor) Command() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}

	words := []string{exe, fakeEditorArg, e.dir}

	if runtime.GOOS == "windows" {
		for i, word := range words {
			if strings.Contains(word, " ") {
				words[i] = `"` + word + `"`
			}
		}
	}

	return strings.Join(words, " ")
}

// Runs returns how many times the fake editor has run.
func (e FakeEditor) Runs() int {
	runs, err := os.ReadFile(filepath.Join(e.dir, "runs"))
	if err != nil {
		return 0
	}

	return len(runs)
}

// Saw returns the content of the file when run number run, counted from 1,
// opened it.
func (e FakeEditor) Saw(tb testing.TB, run int) string {
	tb.Helper()

	return e.read(tb, "seen-", run)
}

// Opened returns the path of the file that run number run, counted from 1,
// opened.
func (e FakeEditor) Opened(tb testing.TB, run int) string {
	tb.Helper()

	return e.read(tb, "path-", run)
}

func (e FakeEditor) read(tb testing.TB, prefix string, run int) string {
	tb.Helper()

	content, err := os.ReadFile(filepath.Join(e.dir, prefix+strconv.Itoa(run)))
	if err != nil {
		tb.Fatalf("read what run %d of the fake editor kept: %v", run, err)
	}

	return string(content)
}

// Hold makes every run of the fake editor wait, once it has read the file,
// until Release. A test holds the editor to do something while a command
// waits for it.
func (e FakeEditor) Hold(tb testing.TB) {
	tb.Helper()

	if err := os.WriteFile(filepath.Join(e.dir, "hold"), nil, 0o600); err != nil {
		tb.Fatalf("hold the fake editor: %v", err)
	}
}

// WaitStarted waits until run number run, counted from 1, has opened its
// file and waits for Release.
func (e FakeEditor) WaitStarted(tb testing.TB, run int) {
	tb.Helper()

	if !waitForFile(filepath.Join(e.dir, "started-"+strconv.Itoa(run))) {
		tb.Fatalf("run %d of the fake editor did not start in %s", run, editorWait)
	}
}

// Release lets every held run of the fake editor go on.
func (e FakeEditor) Release(tb testing.TB) {
	tb.Helper()

	if err := os.WriteFile(filepath.Join(e.dir, "release"), nil, 0o600); err != nil {
		tb.Fatalf("release the fake editor: %v", err)
	}
}

// runFakeEditor is one run of the fake editor on file, with the state in
// dir. It returns the exit code. Its coverage goes to a folder of its own
// in dir, so that runs of the fake editor that overlap, in the tests of
// this package or of any other, never write to the same folder.
func runFakeEditor(dir, file string) int {
	err := OwnCoverage(filepath.Join(dir, "cover-"+strconv.Itoa(os.Getpid())))
	if err == nil {
		err = fakeEdit(dir, file)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "fake editor:", err)

		return 2
	}

	return 0
}

// fakeEdit keeps what the file holds, waits when it is held, and writes
// the content of its round.
func fakeEdit(dir, file string) error {
	run, err := countRun(dir)
	if err != nil {
		return err
	}

	n := strconv.Itoa(run)

	seen, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(dir, "seen-"+n), seen, 0o600); err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(dir, "path-"+n), []byte(file), 0o600); err != nil {
		return err
	}

	if err := waitIfHeld(dir, n); err != nil {
		return err
	}

	content, err := os.ReadFile(filepath.Join(dir, "round-"+n))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	return os.WriteFile(file, content, 0o600)
}

// countRun notes one more run of the fake editor in dir and returns its
// number, counted from 1.
func countRun(dir string) (int, error) {
	file, err := os.OpenFile(filepath.Join(dir, "runs"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}

	if _, err := file.WriteString("x"); err != nil {
		return 0, errors.Join(err, file.Close())
	}

	if err := file.Close(); err != nil {
		return 0, err
	}

	runs, err := os.ReadFile(filepath.Join(dir, "runs"))

	return len(runs), err
}

// waitIfHeld marks that run n started and waits until the test releases
// it, when the test holds the editor.
func waitIfHeld(dir, n string) error {
	_, err := os.Stat(filepath.Join(dir, "hold"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(dir, "started-"+n), nil, 0o600); err != nil {
		return err
	}

	if !waitForFile(filepath.Join(dir, "release")) {
		return errors.New("nobody released the editor")
	}

	return nil
}

// waitForFile waits until the file at path exists, and reports whether it
// does before editorWait ends.
func waitForFile(path string) bool {
	deadline := time.Now().Add(editorWait)

	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}

		time.Sleep(10 * time.Millisecond)
	}

	return false
}
