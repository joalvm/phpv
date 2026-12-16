package doctor

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
)

// projectExtensions checks that the active PHP loads every extension that
// the Composer project in the working folder asks for. It reads the modules
// of the start that started returns, which runs as a shell runs PHP, so it
// sees the extensions that the user's php.ini and environment turn on, and
// reads the names as Composer does. An extension that a php.ini turns on and
// PHP fails to load comes with the line of PHP that says why. A missing
// extension whose php_<name>.dll is in the ext folder of the active version
// is one that phpv ext sync turns on, unless the layer of that version turns
// it off, which phpv ext sync never changes, and every other needs PECL. It is
// skipped when the folder has neither composer.json nor composer.lock, and
// when no version is active. A PHP that does not start is a problem of its
// own.
func (s *Service) projectExtensions(started func() (phpexec.Report, error)) Result {
	const id = "project_extensions"

	dir, err := s.opts.Getwd()
	if err != nil {
		return failed(id, fmt.Errorf("read the working folder: %w", err))
	}

	project, err := composer.ReadProject(dir)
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

	return s.judgeProject(started, id, active, project.ExtensionNames())
}

// judgeProject compares the modules that the active version minor loads with
// the extensions that the project requires.
func (s *Service) judgeProject(started func() (phpexec.Report, error), id, minor string, required []string) Result {
	report, err := started()
	if startup, ok := errors.AsType[*phpexec.StartupError](err); ok {
		return notStarting(id, minor, startup)
	}

	if err != nil {
		return failed(id, err)
	}

	loaded := loadedExtensions(report)

	if names, lines := notLoading(required, loaded, report.Problems); len(names) > 0 {
		message := say("project_extensions_not_loading", minor, console.List(names), strings.Join(lines, "; "))

		return problem(id, message, say("project_extensions_not_loading_hint"), lines)
	}

	versionDir, err := s.home.VersionPath(minor)
	if err != nil {
		return failed(id, err)
	}

	turnOn, needPECL, err := sortMissing(required, loaded, filepath.Join(versionDir, "ext"))
	if err != nil {
		return failed(id, err)
	}

	off, err := s.offInVersion(minor, turnOn)
	if err != nil {
		return failed(id, err)
	}

	if len(off) > 0 {
		return problem(id, say("project_extensions_off", minor, console.List(off)),
			say("project_extensions_off_hint", strings.Join(off, " "), minor), off)
	}

	return judgeExtensions(id, minor, turnOn, needPECL)
}

// offInVersion returns the extensions of names that the layer of the version
// minor turns off.
func (s *Service) offInVersion(minor string, names []string) ([]string, error) {
	path, err := s.home.LayerPath(minor)
	if err != nil {
		return nil, err
	}

	layer, err := phpini.ReadLayer(path)
	if err != nil {
		return nil, err
	}

	var off []string

	for _, name := range names {
		if on, says := layer.Extensions[name]; says && !on {
			off = append(off, name)
		}
	}

	return off, nil
}

// notLoading returns the extensions of required that a line of problems
// says PHP failed to load, though loaded lacks them: their names, sorted,
// and those lines, in the order that PHP printed them.
func notLoading(required []string, loaded map[string]bool, problems []string) (names, lines []string) {
	for _, line := range problems {
		library, ok := phpexec.NotLoaded(line)
		if !ok {
			continue
		}

		name := phpini.ExtensionOf(library)
		if !slices.Contains(required, name) || loaded[name] {
			continue
		}

		names = append(names, name)
		lines = append(lines, line)
	}

	slices.Sort(names)

	return slices.Compact(names), lines
}

// sortMissing returns the extensions of required that loaded lacks, in two
// groups: those that the ext folder extDir has a DLL for, and those with no
// DLL.
func sortMissing(required []string, loaded map[string]bool, extDir string) (turnOn, needPECL []string, err error) {
	for _, name := range required {
		if loaded[name] {
			continue
		}

		has, err := phpini.HasExtensionDLL(extDir, name)
		if err != nil {
			return nil, nil, err
		}

		if has {
			turnOn = append(turnOn, name)
		} else {
			needPECL = append(needPECL, name)
		}
	}

	return turnOn, needPECL, nil
}

// loadedExtensions returns the modules that report says the active PHP
// loads when a terminal runs it, named as Composer names extensions.
func loadedExtensions(report phpexec.Report) map[string]bool {
	loaded := make(map[string]bool, len(report.Modules))
	for _, module := range report.Modules {
		loaded[composer.ExtensionName(module)] = true
	}

	return loaded
}

// judgeExtensions words what the check found: turnOn are the extensions that
// the active version minor does not load and has a DLL for, and needPECL
// those it does not load and has no DLL for. A problem names both groups,
// each with the way to fix it.
func judgeExtensions(id, minor string, turnOn, needPECL []string) Result {
	items := slices.Concat(turnOn, needPECL)
	turnedOn, wanted := console.List(turnOn), console.List(needPECL)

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
