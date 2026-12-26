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
// is one that phpv sync turns on, unless the layer of that version turns
// it off, which phpv sync never changes, and every other needs PECL, except
// the ones that Composer accepts the project without. It is skipped when the
// folder has neither composer.json nor composer.lock, when no version is
// active and when the active one is damaged, which other checks report. A PHP
// that does not start is a problem of its own.
func (s *Service) projectExtensions(started func() (phpexec.Report, error)) Result {
	const id = "project_extensions"

	dir, err := s.opts.Getwd()
	if err != nil {
		return failed(id, fmt.Errorf("read the working folder: %w", err))
	}

	project, err := composer.ReadProject(dir, s.home.ComposerDir())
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

	damaged, err := s.activeDamaged(active)
	if err != nil {
		return failed(id, err)
	}

	if damaged {
		return skip(id, say("active_damaged", active))
	}

	return s.judgeProject(started, id, active, project)
}

// judgeProject compares the modules that the active version minor loads with
// the extensions that project asks for.
func (s *Service) judgeProject(started func() (phpexec.Report, error), id, minor string, project composer.Project) Result {
	report, err := started()
	if startup, ok := errors.AsType[*phpexec.StartupError](err); ok {
		return notStarting(id, minor, startup)
	}

	if err != nil {
		return failed(id, err)
	}

	loaded := phpexec.ExtensionNames(report.Modules)

	if names, lines := notLoading(project.ExtensionNames(), loaded, report.Problems); len(names) > 0 {
		message := say("project_extensions_not_loading", minor, console.Names(names), strings.Join(lines, "; "))

		return problem(id, message, say("project_extensions_not_loading_hint"), lines).naming(names)
	}

	versionDir, err := s.home.VersionPath(minor)
	if err != nil {
		return failed(id, err)
	}

	turnOn, needPECL, err := sortMissing(project.Extensions, loaded, filepath.Join(versionDir, "ext"))
	if err != nil {
		return failed(id, err)
	}

	off, err := s.offInVersion(minor, turnOn)
	if err != nil {
		return failed(id, err)
	}

	if len(off) > 0 {
		return problem(id, say("project_extensions_off", minor, console.Names(off)),
			say("project_extensions_off_hint", strings.Join(off, " "), minor), off).naming(off)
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
// DLL that Composer does not accept the project without.
func sortMissing(required []composer.Extension, loaded map[string]bool, extDir string) (turnOn, needPECL []string, err error) {
	for _, extension := range required {
		if loaded[extension.Name] {
			continue
		}

		has, err := phpini.HasExtensionDLL(extDir, extension.Name)
		if err != nil {
			return nil, nil, err
		}

		switch {
		case has:
			turnOn = append(turnOn, extension.Name)
		case !extension.Provided:
			needPECL = append(needPECL, extension.Name)
		}
	}

	return turnOn, needPECL, nil
}

// judgeExtensions words what the check found: turnOn are the extensions that
// the active version minor does not load and has a DLL for, and needPECL
// those it does not load and has no DLL for. A problem names both groups,
// each with the way to fix it, and the screen of tabs names the tab that
// turns them on.
func judgeExtensions(id, minor string, turnOn, needPECL []string) Result {
	items := slices.Concat(turnOn, needPECL)
	turnedOn, wanted := console.Names(turnOn), console.Names(needPECL)
	project := console.Text{Key: "screen.tab_project"}

	switch {
	case len(items) == 0:
		return pass(id, say("project_extensions_ok", minor))
	case len(needPECL) == 0:
		return problem(id, say("project_extensions_missing", minor, turnedOn), say("project_extensions_sync_hint"), items).
			naming(items).withWays(counted("way_turn_on", len(turnOn), project))
	case len(turnOn) == 0:
		return problem(id, say("project_extensions_pecl", minor, wanted), say("project_extensions_pecl_hint"), items).
			naming(items).withWays(counted("way_pecl", len(needPECL), wanted), counted("way_dll", len(needPECL), minor, project))
	default:
		return problem(id, say("project_extensions_both", minor, turnedOn, wanted), say("project_extensions_both_hint"), items).
			naming(items).withWays(counted("way_turn_on", len(turnOn), project), counted("way_pecl", len(needPECL), wanted))
	}
}
