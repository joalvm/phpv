package app

import (
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/setup"
)

// setupService returns what builds the Service of phpv setup from deps when
// the command runs.
func setupService(deps Deps, out *console.Console) func() (*setup.Service, error) {
	return func() (*setup.Service, error) {
		root, err := home.Resolve(deps.Getenv)
		if err != nil {
			return nil, err
		}

		h := home.New(root, home.Options{BusyWait: deps.BusyWait, Left: traceLeft(out)})

		return setup.New(h, setup.Options{
			UserEnvKey: deps.UserEnvKey,
			Broadcast:  deps.Broadcast,
			Executable: deps.Executable,
			Version:    deps.version(),
			Composer:   composer.New(h, newClient(deps), deps.ComposerURL),
			Getenv:     deps.Getenv,
			PHPWait:    deps.PHPWait,
		}), nil
	}
}
