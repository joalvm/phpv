package phpexectest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cannotLoadFile is the file beside the fake PHP whose lines are the
// extensions that the fake fails to load. It is the name that package
// fakephp reads.
const cannotLoadFile = "fakephp-cannot-load.txt"

// CannotLoad makes the fake PHP in folder fail to load each of modules, like
// pdo_firebird, though the DLL of each is in its ext folder: it prints the
// warning of PHP for a library that it cannot load, as it does for a DLL
// that needs another that is missing, and lists no module for it. Every
// build of the fake is the same program, so this is what makes an extension
// fail in one version and load in another.
func CannotLoad(tb testing.TB, folder string, modules ...string) {
	tb.Helper()

	text := strings.Join(modules, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(folder, cannotLoadFile), []byte(text), 0o600); err != nil {
		tb.Fatalf("write the extensions that the fake PHP in %s fails to load: %v", folder, err)
	}
}
