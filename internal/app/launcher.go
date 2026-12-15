package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/phpexec"
)

// launcherName is the name, without its extension and without case, that
// makes the phpv binary the launcher of Composer: phpv setup copies the
// binary as composer.exe.
const launcherName = "composer"

// isLauncher reports whether the program at executable is the launcher.
func isLauncher(executable string) bool {
	base := filepath.Base(executable)

	return strings.EqualFold(strings.TrimSuffix(base, filepath.Ext(base)), launcherName)
}

// launch runs the launcher of Composer for one run: every argument of deps
// goes to composer.phar, none is a flag of phpv, and no command is built.
// It returns the exit code of Composer. An error of the launcher prints as
// text, with the error table, and the exit code is the one of that error.
func launch(deps Deps) int {
	out := newConsole(deps, globalFlags{}, newTranslator(deps))

	service, err := composerService(deps, out)()
	if err != nil {
		return out.Report(err, errorTable())
	}

	streams := phpexec.Streams{Stdin: deps.Stdin, Stdout: deps.Stdout, Stderr: deps.Stderr}

	code, err := service.Launch(context.Background(), deps.Args, streams)
	if err != nil {
		return out.Report(err, errorTable())
	}

	return code
}
