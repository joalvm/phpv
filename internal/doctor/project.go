package doctor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/phpexec"
)

// projectExtensions checks that the active PHP loads every extension that
// the Composer project in the working folder asks for. It reads the modules
// of the start that started returns, which runs as a shell runs PHP, so it
// sees the extensions that the user's php.ini and environment turn on, and
// reads the names as Composer does. A missing
// extension whose php_<name>.dll is in the ext folder of the active version
// is one that phpv ext sync turns on, and every other needs PECL. It is
// skipped when the folder has neither composer.json nor composer.lock, and
// when no version is active. A PHP that does not start is a problem of its
// own.
func (s *Service) projectExtensions(started func() (phpexec.Report, error)) Result {
	const id = "project_extensions"

	dir, err := s.opts.Getwd()
	if err != nil {
		return failed(id, fmt.Errorf("read the working folder: %w", err))
	}

	required, err := composer.ProjectExtensions(dir)
	if _, none := errors.AsType[*composer.ProjectMissingError](err); none {
		return skip(id, say("no_project"))
	}

	if err != nil {
		return failed(id, err)
	}

	active, err := s.home.Active()
	if err != nil {
		return failed(id, err)
	}

	if active == "" {
		return skip(id, say("no_active_version"))
	}

	return s.judgeProject(started, id, active, required)
}

// judgeProject compares the modules that the active version minor loads with
// the extensions that the project requires.
func (s *Service) judgeProject(started func() (phpexec.Report, error), id, minor string, required []string) Result {
	loaded, err := loadedExtensions(started)
	if startup, ok := errors.AsType[*phpexec.StartupError](err); ok {
		return notStarting(id, minor, startup)
	}

	if err != nil {
		return failed(id, err)
	}

	versionDir, err := s.home.VersionPath(minor)
	if err != nil {
		return failed(id, err)
	}

	turnOn, needPECL := sortMissing(required, loaded, filepath.Join(versionDir, "ext"))

	return judgeExtensions(id, minor, turnOn, needPECL)
}

// sortMissing returns the extensions of required that loaded lacks, in two
// groups: those whose php_<name>.dll is in the ext folder extDir, and those
// with no DLL.
func sortMissing(required []string, loaded map[string]bool, extDir string) (turnOn, needPECL []string) {
	for _, name := range required {
		switch {
		case loaded[name]:
		case hasDLL(extDir, name):
			turnOn = append(turnOn, name)
		default:
			needPECL = append(needPECL, name)
		}
	}

	return turnOn, needPECL
}

// loadedExtensions returns the modules that the active PHP loads when a
// terminal runs it, from the start that started returns, named as Composer
// names extensions.
func loadedExtensions(started func() (phpexec.Report, error)) (map[string]bool, error) {
	report, err := started()
	if err != nil {
		return nil, err
	}

	loaded := make(map[string]bool, len(report.Modules))
	for _, module := range report.Modules {
		loaded[composer.ExtensionName(module)] = true
	}

	return loaded, nil
}

// hasDLL reports whether the ext folder dir holds php_<name>.dll.
func hasDLL(dir, name string) bool {
	info, err := os.Stat(filepath.Join(dir, "php_"+name+".dll"))

	return err == nil && info.Mode().IsRegular()
}

// judgeExtensions words what the check found: turnOn are the extensions that
// the active version minor does not load and has a DLL for, and needPECL
// those it does not load and has no DLL for. A problem names both groups,
// each with the way to fix it.
func judgeExtensions(id, minor string, turnOn, needPECL []string) Result {
	items := slices.Concat(turnOn, needPECL)
	turnedOn, wanted := strings.Join(turnOn, ", "), strings.Join(needPECL, ", ")

	switch {
	case len(items) == 0:
		return pass(id, say("project_extensions_ok", minor))
	case len(needPECL) == 0:
		return problem(id, say("project_extensions_missing", minor, turnedOn), say("project_extensions_sync_hint"), items)
	case len(turnOn) == 0:
		return problem(id, say("project_extensions_pecl", minor, wanted), say("project_extensions_pecl_hint"), items)
	default:
		return problem(id, say("project_extensions_both", minor, turnedOn, wanted), say("project_extensions_both_hint"), items)
	}
}
