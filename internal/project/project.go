// Package project compares the Composer project of a folder with the PHP of
// the machine, and turns on the extensions that the project asks for: the
// use cases of phpv sync.
package project

import (
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// Service compares a project with the installed versions of PHP.
type Service struct {
	home     home.Home
	ini      *phpini.Service
	composer *composer.Service
}

// New returns the Service of h, which turns extensions on through ini and asks
// phar, the Service of Composer, what platform it sees.
func New(h home.Home, ini *phpini.Service, phar *composer.Service) *Service {
	return &Service{home: h, ini: ini, composer: phar}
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

	// applied says that the run turned on what it had to, so an extension
	// that is still pending stays off.
	applied bool
}

// Report is what the project asks for and what the PHP of the machine gives
// it: the first fields of the document of phpv sync --json.
type Report struct {
	// Project is the name of the project.
	Project string `json:"project"`
	// PHP is the PHP that the project asks for and the one it is compared
	// with.
	PHP PHP `json:"php"`
	// Extensions are the extensions that the project asks for, sorted by
	// name, each with its state before the run.
	Extensions []Extension `json:"extensions"`
	// Composer is the version of the Composer that said what platform PHP has,
	// or empty when none did.
	Composer string `json:"composer"`
	// Requirements are what the project asks of the platform, each with its
	// verdict, never nil.
	Requirements []Check `json:"requirements"`

	// unchecked is why Composer did not answer, or nil when it did.
	unchecked error
	// dir is the folder of the project.
	dir string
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

// Pending returns how many extensions the project asks for are in the state
// Pending: what Enter turns on.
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
	project, err := composer.ReadProject(req.Dir, s.home.ComposerDir())
	if err != nil {
		return Report{}, err
	}

	minor, err := s.version(req.Version)
	if req.AllowNone && withoutPHP(err) {
		r := readRules(project)

		return Report{
			Project: project.Name, PHP: judge(project, r, "", nil), Extensions: []Extension{}, Requirements: []Check{},
			rules: r,
		}, nil
	}

	if err != nil {
		return Report{}, err
	}

	return s.compare(ctx, project, minor, req)
}

// compare returns the report of p against the PHP of minor, which is
// installed.
func (s *Service) compare(ctx context.Context, p composer.Project, minor string, req Request) (Report, error) {
	decide := stater(stateOf)
	if req.Version != "" {
		decide = stateInLayer
	}

	var patch *phpbuild.Version
	if found, known := s.home.Patch(minor); known {
		patch = &found
	}

	r := readRules(p)
	report := Report{
		Project:      p.Name,
		PHP:          judge(p, r, minor, patch),
		Extensions:   []Extension{},
		Requirements: []Check{},
		rules:        r,
		version:      req.Version,
		dir:          req.Dir,
	}

	var found loading

	if hasExtensions(p) {
		var err error
		if found, err = s.loading(ctx, minor, decide); err != nil {
			return Report{}, err
		}

		report.Extensions = found.extensions(p)
	}

	err := s.checkPlatform(ctx, &report, minor, facts{project: p, loading: found, patch: patch, applied: req.applied})

	return report, err
}

// recheck returns report, the one of a project before the run turned its
// extensions on, with the requirements as the run left them.
func (s *Service) recheck(ctx context.Context, report Report) (Report, error) {
	if report.Pending() == 0 {
		return report, nil
	}

	after, err := s.Inspect(ctx, Request{Dir: report.dir, Version: report.version, applied: true})
	if err != nil {
		return report, err
	}

	report.Composer, report.Requirements, report.unchecked = after.Composer, after.Requirements, after.unchecked

	return report, nil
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
