package doctor

import (
	"errors"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
)

// versionFolders checks that every version that phpv holds has its php.exe. A
// problem names the damaged versions, and repairs each one with a step of its
// own. It is skipped when phpv holds no version, installed or damaged.
func (s *Service) versionFolders() Result {
	const id = "versions"

	installed, err := s.home.Installed()
	if err != nil {
		return failed(id, err)
	}

	damaged, err := s.home.Damaged()
	if err != nil {
		return failed(id, err)
	}

	switch {
	case len(damaged) > 0:
		return damagedVersions(id, damaged)
	case len(installed) == 0:
		return skip(id, say("no_versions"))
	}

	return pass(id, say("versions_ok")).withDatum(counted("versions_ok_count", len(installed), len(installed)))
}

// damagedVersions returns the problem of the damaged versions.
func damagedVersions(id string, damaged []home.DamagedVersion) Result {
	var (
		minors []string
		steps  []Text
	)

	for _, version := range damaged {
		minors = append(minors, version.Minor)
		steps = append(steps, repairStep(version.Minor))
	}

	message := say("versions_damaged", console.List(minors))

	return problem(id, message, say("versions_damaged_hint"), minors).
		withDatum(counted("versions_damaged_count", len(minors), len(minors))).
		withSteps(steps...)
}

// repairStep says how to repair the damaged version minor.
func repairStep(minor string) Text {
	return say("versions_damaged_fix", minor, minor)
}

// activeDamaged reports whether the active version minor has no php.exe, so no
// check can start its PHP.
func (s *Service) activeDamaged(minor string) (bool, error) {
	err := s.home.CheckDamaged(minor)
	if _, damaged := errors.AsType[*home.DamagedError](err); damaged {
		return true, nil
	}

	return false, err
}

// damagedIni is the problem of php_ini_read when the active version minor is
// damaged: there is no PHP to read a php.ini.
func damagedIni(id, minor string) Result {
	message := say("php_ini_read_damaged", minor)

	return problem(id, message, say("php_ini_read_damaged_hint", minor), []string{minor}).
		withSteps(repairStep(minor))
}
