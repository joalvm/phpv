package phpexectest

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// knowsFile is the file beside the fake PHP whose lines are the settings
// that the fake knows besides its own, as name=value. It is the name that
// package fakephp reads.
const knowsFile = "fakephp-settings.txt"

// Knows makes the fake PHP in folder know each directive of settings, with
// its value as the one that PHP gives it by default, besides those that
// every build of the fake knows. A php.ini that sets it wins.
func Knows(tb testing.TB, folder string, settings map[string]string) {
	tb.Helper()

	var text strings.Builder

	for _, name := range slices.Sorted(maps.Keys(settings)) {
		text.WriteString(name + "=" + settings[name] + "\n")
	}

	if err := os.WriteFile(filepath.Join(folder, knowsFile), []byte(text.String()), 0o600); err != nil {
		tb.Fatalf("write the settings that the fake PHP in %s knows: %v", folder, err)
	}
}
