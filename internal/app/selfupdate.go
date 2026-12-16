package app

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/selfupdate"
)

// selfupdateService returns what builds the Service of phpv self-update
// from deps when the command runs. A machine without a phpv folder has no
// Composer launcher to refresh, so it still updates phpv.
func selfupdateService(deps Deps, out *console.Console) func() (*selfupdate.Service, error) {
	return func() (*selfupdate.Service, error) {
		client := newClient(deps)

		// A phpv folder that no variable names has no launcher to refresh.
		service, _ := composerService(deps, out)()

		return selfupdate.New(client, selfupdate.Options{
			Executable:   deps.Executable,
			Version:      deps.version(),
			ReleasesURL:  deps.ReleasesURL,
			Composer:     service,
			UninstallKey: deps.UninstallKey,
			Now:          deps.Now,
		}), nil
	}
}

// cleanOldPhpv deletes the phpv.exe.old that a phpv self-update left beside
// the running program, once the phpv that renamed itself to it has ended.
// It never changes what the command does: a file that a phpv started before
// the update still runs from stays, a line goes to stderr with --verbose,
// and a later command tries again.
func cleanOldPhpv(deps Deps, out *console.Console) {
	if err := selfupdate.Clean(deps.Executable); err != nil {
		out.Trace("%v", err)
	}
}
