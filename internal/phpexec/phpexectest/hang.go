package phpexectest

import (
	"os"
	"path/filepath"
	"testing"
)

// HangFile is the file beside the fake PHP that makes it keep running until
// it is stopped. It is the name that package fakephp reads: a build that has
// it among its files starts a fake that never ends.
const HangFile = "fakephp-hangs.txt"

// Hang makes the fake PHP in folder never end, whatever it is asked, as a
// php.exe does that a debugger holds while it waits for an IDE: the run
// that started it must stop it. A fake that nobody stops gives up after
// twenty seconds, so a test that forgets to stop it does not hang.
func Hang(tb testing.TB, folder string) {
	tb.Helper()

	if err := os.WriteFile(filepath.Join(folder, HangFile), nil, 0o600); err != nil {
		tb.Fatalf("write the hang file of the fake PHP in %s: %v", folder, err)
	}
}
