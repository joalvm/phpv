package phpexectest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// builtInFile is the file beside the fake PHP whose lines are the modules
// that the fake lists besides its own. It is the name that package fakephp
// reads.
const builtInFile = "fakephp-built-in.txt"

// BuildIn makes the fake PHP in folder list each of modules, like redis,
// as a module that its build holds, for php -n -m. Every build of the fake
// is the same program, so this is what makes one build differ from
// another.
func BuildIn(tb testing.TB, folder string, modules ...string) {
	tb.Helper()

	text := strings.Join(modules, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(folder, builtInFile), []byte(text), 0o600); err != nil {
		tb.Fatalf("write the modules that the fake PHP in %s holds: %v", folder, err)
	}
}
