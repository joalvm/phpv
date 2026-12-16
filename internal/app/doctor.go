package app

import (
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/doctor"
	"github.com/joalvm/phpv/internal/download"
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

		h := home.New(root, home.Options{})

		return doctor.New(h, doctor.Options{
			Getenv:         deps.Getenv,
			Environ:        deps.Environ,
			Getwd:          deps.Getwd,
			UserEnvKey:     deps.UserEnvKey,
			Version:        deps.version(),
			Composer:       composer.New(h, download.New(deps.Download), deps.ComposerURL),
			CheckVCRuntime: deps.CheckVCRuntime,
			VCRuntimeURL:   deps.vcRuntimeLink(),
			PHPWait:        deps.PHPWait,
			FolderAccess:   deps.FolderAccess,
		}), nil
	}
}

// vcRuntimeLink returns the first link of the installer of the VC++
// runtime that deps gives, or none, so that phpv doctor gives Microsoft's.
func (deps Deps) vcRuntimeLink() string {
	if len(deps.VCRuntimeURLs) == 0 {
		return ""
	}

	return deps.VCRuntimeURLs[0]
}
