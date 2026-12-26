package doctor

import (
	"path/filepath"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// phpIniCurrent checks that the php.ini of every installed version has what
// the settings give, so that none is late (see phpini.Service.Stale). It
// starts no PHP. It is skipped when no version is installed.
func (s *Service) phpIniCurrent() Result {
	const id = "php_ini_current"

	minors, err := s.home.Installed()
	if err != nil {
		return failed(id, err)
	}

	if len(minors) == 0 {
		return skip(id, say("no_versions"))
	}

	stale, err := phpini.New(s.home).Stale(minors)
	if err != nil {
		return failed(id, err)
	}

	if len(stale) == 0 {
		return pass(id, say("php_ini_current_ok"))
	}

	paths := make([]string, 0, len(stale))
	for _, minor := range stale {
		paths = append(paths, filepath.Join(s.home.VersionsDir(), minor, "php.ini"))
	}

	list := console.List(stale)

	return problem(id, say("php_ini_current", list), say("php_ini_current_hint"), paths).withDatum(value(list.String()))
}
