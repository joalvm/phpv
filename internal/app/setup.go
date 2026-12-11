package app

import (
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/setup"
)

// setupService returns what builds the Service of phpv setup from deps when
// the command runs.
func setupService(deps Deps) func() (*setup.Service, error) {
	return func() (*setup.Service, error) {
		root, err := home.Resolve(deps.Getenv)
		if err != nil {
			return nil, err
		}

		h := home.New(root, home.Options{})

		return setup.New(h, setup.Options{
			UserEnvKey: deps.UserEnvKey,
			Broadcast:  deps.Broadcast,
			Executable: deps.Executable,
			Version:    deps.version(),
			Composer:   composer.New(h, download.New(deps.Download), deps.ComposerURL),
			Getenv:     deps.Getenv,
		}), nil
	}
}
