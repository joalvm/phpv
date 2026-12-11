package app

import (
	"github.com/joalvm/phpv/internal/doctor"
	"github.com/joalvm/phpv/internal/home"
)

// doctorService returns what builds the Service of phpv doctor from deps
// when the command runs.
func doctorService(deps Deps) func() (*doctor.Service, error) {
	return func() (*doctor.Service, error) {
		root, err := home.Resolve(deps.Getenv)
		if err != nil {
			return nil, err
		}

		return doctor.New(home.New(root, home.Options{}), doctor.Options{
			Getenv:     deps.Getenv,
			UserEnvKey: deps.UserEnvKey,
		}), nil
	}
}
