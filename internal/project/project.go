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

// Request says which project to compare with the active PHP.
type Request struct {
	// Dir is the folder of the project.
	Dir string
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
	// PHP is the PHP that the project asks for and the active one, which it is
	// compared with.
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
}

// SyncRequest returns the sync that turns on the extensions of r that are
// pending, except the ones of unmarked, and leaves every other one as it is:
// what the table of the project says, and nothing else.
func (r Report) SyncRequest(unmarked []string) phpini.SyncRequest {
	request := phpini.SyncRequest{Version: r.PHP.Minor}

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

// Inspect reads the project in req.Dir and compares it with the active PHP. A
// folder with no composer.json and no composer.lock is the
// *composer.ProjectMissingError of composer.ReadProject; a damaged active
// version, a *home.DamagedError; with none installed it is a
// *phpini.NoVersionsError, and with none active, a *NoActiveError, unless req
// allows none. A PHP that does not run is a *phpini.PHPError.
func (s *Service) Inspect(ctx context.Context, req Request) (Report, error) {
	project, err := composer.ReadProject(req.Dir, s.home.ComposerDir())
	if err != nil {
		return Report{}, err
	}

	minor, err := s.activeVersion()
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
		dir:          req.Dir,
	}

	var found loading

	if hasExtensions(p) {
		var err error
		if found, err = s.loading(ctx, minor); err != nil {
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

	after, err := s.Inspect(ctx, Request{Dir: report.dir, applied: true})
	if err != nil {
		return report, err
	}

	report.Composer, report.Requirements, report.unchecked = after.Composer, after.Requirements, after.unchecked

	return report, nil
}

// activeVersion returns the active version. A damaged one is named before the
// machine is said to have no PHP.
func (s *Service) activeVersion() (string, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return "", err
	}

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
		return "", &NoActiveError{}
	default:
		return active, nil
	}
}

// withoutPHP reports whether err says that the machine has no PHP to compare
// with: none installed, or none active.
func withoutPHP(err error) bool {
	_, noneInstalled := errors.AsType[*phpini.NoVersionsError](err)
	_, noneActive := errors.AsType[*NoActiveError](err)

	return noneInstalled || noneActive
}
