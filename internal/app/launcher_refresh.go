package app

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/doctor"
)

// refreshLauncher brings bin\composer.exe to the version of this phpv,
// before a command runs, so a Composer started after an update of phpv
// runs the launcher of the new version. newRoot runs it for every command
// but phpv setup, which copies the launcher itself, and phpv doctor, which
// changes nothing. It does nothing without a program path or a phpv
// folder, since no launcher lies there to refresh. It never changes what
// the command does: a copy that fails goes to stderr with --verbose, and
// the next command tries again.
func refreshLauncher(deps Deps, out *console.Console) {
	if deps.Executable == "" {
		return
	}

	service, err := composerService(deps, out)()
	if err != nil {
		return
	}

	if _, err := service.RefreshLauncher(deps.Executable, deps.version()); err != nil {
		out.Trace("could not refresh the launcher: %v", err)
	}
}

// readsOnly reports whether args run a command that must leave the phpv
// folder as it is, and so cannot delete phpv.exe.old first: phpv doctor.
// The command is the first argument that is no flag: the flags of phpv take
// no value, so none of them hides it.
func readsOnly(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}

		if !strings.HasPrefix(arg, "-") {
			return arg == doctor.Name
		}
	}

	return false
}
