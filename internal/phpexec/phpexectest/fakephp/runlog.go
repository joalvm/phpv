package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// runLogName is the file beside php.exe that receives one line for each
// run, the arguments of the command line. A test that counts what runs
// creates it; no log, no file written.
const runLogName = "phpv-fakephp-runs.log"

// logRun appends the arguments of a run to the log beside php.exe, when a
// test created it. It is a log of a copy of the fake in one folder, so two
// versions of a test never share their count.
func logRun(dir string, args []string) error {
	file, err := os.OpenFile(filepath.Join(dir, runLogName), os.O_WRONLY|os.O_APPEND, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("open the run log: %w", err)
	}

	_, werr := file.WriteString(strings.Join(args, " ") + "\n")

	return errors.Join(werr, file.Close())
}
