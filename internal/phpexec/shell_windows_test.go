package phpexec

import (
	"errors"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// vcRuntimeMissing is the exit code of a process that Windows could not
// start because a DLL was not found, 0xC0000135. Linux and macOS cut an exit
// code to 8 bits, so only Windows tests it.
const vcRuntimeMissing = 3221225781

func TestPHP_LoadedIniKeepsTheWholeExitCodeOfAPHPThatWindowsCouldNotStart(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	phpexectest.Refuse(t, dir, vcRuntimeMissing)

	_, err := php.LoadedIni(t.Context())

	startup, ok := errors.AsType[*StartupError](err)
	if !ok || startup.ExitCode != vcRuntimeMissing || len(startup.Lines) != 0 {
		t.Errorf("LoadedIni of a PHP that exits with %d = %v; want a *StartupError with that code and no line", vcRuntimeMissing, err)
	}
}
