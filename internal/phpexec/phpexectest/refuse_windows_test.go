package phpexectest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRefuse_ExitsWithTheWholeCodeThatWindowsGivesAProcessThatCouldNotStart(t *testing.T) {
	t.Parallel()

	// 0xC0000135, a DLL that was not found. Linux and macOS cut an exit code
	// to 8 bits, so only Windows tests it.
	const vcRuntimeMissing = 3221225781

	fake := Build(t)
	folder := t.TempDir()

	if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", folder, err)
	}

	Refuse(t, folder, vcRuntimeMissing)

	err := exec.CommandContext(t.Context(), filepath.Join(folder, filepath.Base(fake)), "-n", "-m").Run()

	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != vcRuntimeMissing {
		t.Errorf("php -n -m after Refuse with %d = %v; want an exit with that code", vcRuntimeMissing, err)
	}
}
