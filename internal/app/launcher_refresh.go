package app

import "github.com/joalvm/phpv/internal/console"

// refreshLauncher brings bin\composer.exe to the version of this phpv,
// before a command runs, so a Composer started after an update of phpv
// runs the launcher of the new version. It does nothing without a program
// path or a phpv folder, since no launcher lies there to refresh. It never
// changes what the command does: a copy that fails goes to stderr with
// --verbose, and the next command tries again.
func refreshLauncher(deps Deps, out *console.Console) {
	if deps.Executable == "" {
		return
	}

	service, err := composerService(deps)()
	if err != nil {
		return
	}

	if _, err := service.RefreshLauncher(deps.Executable, deps.version()); err != nil {
		out.Trace("could not refresh the launcher: %v", err)
	}
}
