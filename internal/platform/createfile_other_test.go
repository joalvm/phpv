//go:build !windows

package platform

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// pausingReader pauses before each read, so the file that CreateFile fills
// stays open for a while, which is when a program that starts keeps a copy
// of it.
type pausingReader struct{ src io.Reader }

func (r pausingReader) Read(p []byte) (int, error) {
	time.Sleep(time.Millisecond)

	return r.src.Read(p)
}

// keepStartingPrograms starts the program at path again and again, until
// stop closes. What each run does or says does not matter: the runs only
// fork, as the runs of php.exe of other tests do.
func keepStartingPrograms(path string, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		default:
			_ = exec.Command(path).Run()
		}
	}
}

func TestCreateFile_ALaterRunOfTheFileNeverFindsItBusy(t *testing.T) {
	t.Parallel()

	quick, err := exec.LookPath("true")
	if err != nil {
		t.Skipf("no program to start while the files are written: %v", err)
	}

	dir := t.TempDir()
	stop := make(chan struct{})

	var starters sync.WaitGroup

	t.Cleanup(func() {
		close(stop)
		starters.Wait()
	})

	for range 4 {
		starters.Go(func() { keepStartingPrograms(quick, stop) })
	}

	// Without the hold on starting programs, one of the four that start
	// while the file is open keeps it until it runs its own program, and
	// the run that follows is refused: it fails within the first files.
	const script = "#!/bin/sh\nexit 0\n"

	for i := range 100 {
		path := filepath.Join(dir, "program-"+strconv.Itoa(i))

		if err := CreateFile(path, 0o755, pausingReader{src: strings.NewReader(script)}); err != nil {
			t.Fatalf("CreateFile(%s) error = %v", path, err)
		}

		if err := exec.Command(path).Run(); err != nil {
			t.Fatalf("run %s just after CreateFile wrote it, while other programs start = %v (text file busy: %t), want it to run",
				path, err, errors.Is(err, syscall.ETXTBSY))
		}
	}
}

func TestCreateFile_GivesTheFileItsPermission(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.exe")

	if err := CreateFile(path, 0o755, strings.NewReader("a program")); err != nil {
		t.Fatalf("CreateFile(%s) error = %v", path, err)
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Errorf("the file that CreateFile made with 0o755 has the mode %v, %v, want one that runs", info.Mode(), err)
	}
}
