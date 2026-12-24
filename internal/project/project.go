// Package project compares the Composer project of a folder with the PHP of
// the machine, and turns on the extensions that the project asks for: the
// use cases of phpv sync.
package project

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// Service compares a project with the installed versions of PHP.
type Service struct {
	home home.Home
	ini  *phpini.Service
	wait time.Duration
}

// New returns the Service of h, which turns extensions on through ini.
func New(h home.Home, ini *phpini.Service) *Service {
	return &Service{home: h, ini: ini}
}

// WithPHPWait returns a Service like s whose runs of PHP, which list the
// modules that a version builds in, are stopped after wait. Zero means the
// default of phpexec.
func (s *Service) WithPHPWait(wait time.Duration) *Service {
	copied := *s
	copied.wait = wait

	return &copied
}

// Request says which project to compare, and with which PHP.
type Request struct {
	// Dir is the folder of the project.
	Dir string
	// Version is the minor version to compare the project with, which must
	// be installed. Empty means the active version.
	Version string
	// AllowNone makes a machine with no PHP to compare with a report of its
	// own, with no PHP and no extensions, in place of an error: for a run that
	// chooses one.
	AllowNone bool
}

// Report is what the project asks for and what the PHP of the machine gives
// it: the first three fields of the document of phpv sync --json.
type Report struct {
	// Project is the name of the project.
	Project string `json:"project"`
	// PHP is the PHP that the project asks for and the one it is compared
	// with.
	PHP PHP `json:"php"`
	// Extensions are the extensions that the project asks for, sorted by
	// name, each with its state before the run.
	Extensions []Extension `json:"extensions"`

	// rules is what the project asks of the version of PHP, for the
	// questions that come after the comparison.
	rules rules
	// version is the version that the request named, whose layer a sync of
	// the project writes, or empty for the global one.
	version string
	// placed is the order of the names in the table, when it is not the one of
	// its states: see Placed.
	placed []string
}

// SyncRequest returns the sync that turns on the extensions of r that are
// pending, except the ones of unmarked, and leaves every other one as it is:
// what the table of the project says, and nothing else.
func (r Report) SyncRequest(unmarked []string) phpini.SyncRequest {
	request := phpini.SyncRequest{Version: r.version}

	for _, extension := range r.Extensions {
		request.Names = append(request.Names, extension.Name)

		if extension.State != Pending || slices.Contains(unmarked, extension.Name) {
			request.Leave = append(request.Leave, extension.Name)
		}
	}

	return request
}

// NeedsAnotherPHP reports whether the PHP that the report compares the project
// with does not meet it, or there is none: the user has to choose another.
func (r Report) NeedsAnotherPHP() bool {
	return r.PHP.Minor == "" || r.PHP.refused()
}

// Pending returns how many extensions the project asks for that no layer turns
// on yet, and that the build has a DLL for: what Enter turns on.
func (r Report) Pending() int {
	return len(pendingNames(r.Extensions))
}

// Inspect reads the project in req.Dir and compares it with the PHP that
// req names. A folder with no composer.json and no composer.lock is the
// *composer.ProjectMissingError of composer.ReadProject; a version that is
// not installed, a *phpini.NotInstalledError; a damaged one, named or
// active, a *home.DamagedError; with none installed it is a
// *phpini.NoVersionsError, and with none active and none named, a
// *phpini.NoActiveVersionError, unless req allows none. A PHP that does not
// run is a *phpini.PHPError.
func (s *Service) Inspect(ctx context.Context, req Request) (Report, error) {
	project, err := composer.ReadProject(req.Dir)
	if err != nil {
		return Report{}, err
	}

	minor, err := s.version(req.Version)
	if req.AllowNone && withoutPHP(err) {
		r := readRules(project)

		return Report{Project: project.Name, PHP: judge(project, r, "", nil), Extensions: []Extension{}, rules: r}, nil
	}

	if err != nil {
		return Report{}, err
	}

	decide := stater(stateOf)
	if req.Version != "" {
		decide = stateInLayer
	}

	extensions, err := s.extensions(ctx, project, minor, decide)
	if err != nil {
		return Report{}, err
	}

	var patch *phpbuild.Version
	if found, known := s.home.Patch(minor); known {
		patch = &found
	}

	r := readRules(project)

	return Report{
		Project:    project.Name,
		PHP:        judge(project, r, minor, patch),
		Extensions: extensions,
		rules:      r,
		version:    req.Version,
	}, nil
}

// version returns the minor version to compare with: want when it is not
// empty, which must be installed, and the active one otherwise.
func (s *Service) version(want string) (string, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return "", err
	}

	if want == "" {
		return s.activeVersion(installed)
	}

	if !slices.Contains(installed, want) {
		if err := s.home.CheckDamaged(want); err != nil {
			return "", err
		}

		return "", &phpini.NotInstalledError{Version: want}
	}

	return want, nil
}

// activeVersion returns the active version, for a run that names none, among
// the installed ones. A damaged active version is named before the machine is
// said to have no PHP.
func (s *Service) activeVersion(installed []string) (string, error) {
	active, activeErr := s.home.Active()
	if activeErr == nil {
		if err := s.home.CheckDamaged(active); err != nil {
			return "", err
		}
	}

	switch {
	case len(installed) == 0:
		return "", &phpini.NoVersionsError{}
	case activeErr != nil:
		return "", activeErr
	case active == "":
		return "", &phpini.NoActiveVersionError{}
	default:
		return active, nil
	}
}

// withoutPHP reports whether err says that the machine has no PHP to compare
// with: none installed, or none active.
func withoutPHP(err error) bool {
	_, noneInstalled := errors.AsType[*phpini.NoVersionsError](err)
	_, noneActive := errors.AsType[*phpini.NoActiveVersionError](err)

	return noneInstalled || noneActive
}
