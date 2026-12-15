package main

import (
	"io"
	"os"
	"path/filepath"
	"time"
)

// hangFile is the file beside php.exe that makes the fake keep running, as a
// php.exe does that a debugger holds while it waits for an IDE. It is the
// name that package phpexectest writes.
const hangFile = "fakephp-hangs.txt"

// hangs reports whether the hang file is in dir.
func hangs(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, hangFile))

	return err == nil
}

// hang prints nothing and keeps running until whoever started it stops it.
// A fake that nobody stops gives up after the patience of the process, with
// exit code 1, so a test whose wait never comes fails on its own and does
// not hang the suite.
func hang(proc process, stderr io.Writer) int {
	patience := proc.patience
	if patience == 0 {
		patience = defaultPatience
	}

	time.Sleep(patience)

	return refuse(stderr, "fakephp: "+hangFile+" is there and nobody stopped the fake\n", 1)
}
