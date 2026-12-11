package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// refusalFile is the file beside php.exe that makes the fake not start, as
// a php.exe does when a DLL that it needs is missing. Its first line is the
// exit code, and the lines after it are what the fake prints on stderr.
const refusalFile = "fakephp-refuses.txt"

// refusal reads the refusal file in dir. It returns the exit code and what
// to print on stderr, and false when there is no such file. A file whose
// first line is no number is a mistake of the test, which exits with 1 and
// says so.
func refusal(dir string) (int, string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, refusalFile))
	if err != nil {
		return 0, "", false
	}

	first, rest, _ := strings.Cut(string(data), "\n")

	code, err := strconv.Atoi(strings.TrimSpace(first))
	if err != nil {
		return 1, "fakephp: " + refusalFile + " must start with an exit code\n", true
	}

	return code, rest, true
}
