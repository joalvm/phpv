package phpexectest

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// refusalFile is the file beside the fake PHP that makes it not start. It
// is the name that package fakephp reads.
const refusalFile = "fakephp-refuses.txt"

// Refuse makes the fake PHP in folder not start, as a php.exe does when a
// DLL that it needs is missing: it prints each of lines on stderr, and
// exits with code, whatever it is asked.
func Refuse(tb testing.TB, folder string, code int, lines ...string) {
	tb.Helper()

	text := strconv.Itoa(code) + "\n" + strings.Join(lines, "\n")
	if len(lines) > 0 {
		text += "\n"
	}

	if err := os.WriteFile(filepath.Join(folder, refusalFile), []byte(text), 0o600); err != nil {
		tb.Fatalf("write the refusal of the fake PHP in %s: %v", folder, err)
	}
}
