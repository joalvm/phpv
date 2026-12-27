package composer

import (
	"context"
	"fmt"
	"strings"
)

// noProgress keeps the bars of a download out of the lines of a change.
const noProgress = "--no-progress"

// UpdateGlobal takes the global package of state to a new version, and
// returns the one that was installed and the one that is now. When
// composer.json allows the latest version, or nothing is known of it, it runs
// composer global update; when it does not, composer global require, which
// changes what composer.json asks. Both take the dependencies along.
//
// say, when not nil, gets each line that Composer prints as it prints it. The
// errors are those of Launch, a *GlobalError, and one that names
// installed.json when it cannot be read.
func (s *Service) UpdateGlobal(ctx context.Context, state GlobalState, say func(string)) (from, to string, err error) {
	verb := "require"
	if state.Allowed || state.Latest == "" {
		verb = "update"
	}

	c := globalCommand{action: updateAction, pkg: state.Name, args: []string{verb, state.Name, "--with-dependencies"}, quiet: []string{noProgress}}
	// composer.json may name a package with capitals, which Composer takes.
	if err := c.checkName(strings.ToLower(state.Name)); err != nil {
		return "", "", err
	}

	before, err := s.installedGlobal(state.Name)
	if err != nil {
		return "", "", err
	}

	after, err := s.change(ctx, c, say)
	if err != nil {
		return "", "", err
	}

	return before.Version, after.Version, nil
}

// RemoveGlobal runs composer global remove of the package name. A package that
// is not there is no error: Composer ends well. Its other parameters and errors
// are those of UpdateGlobal.
func (s *Service) RemoveGlobal(ctx context.Context, name string, say func(string)) error {
	c := globalCommand{action: removeAction, pkg: name, args: []string{"remove", name}, quiet: []string{noProgress}}
	if err := c.checkName(strings.ToLower(name)); err != nil {
		return err
	}

	_, err := s.runGlobal(ctx, c, say)

	return err
}

// AddGlobal runs composer global require of the package name, as packagist.org
// names it, and returns the version that it installed and the names of its
// commands. Its other parameters and errors are those of UpdateGlobal.
func (s *Service) AddGlobal(ctx context.Context, name string, say func(string)) (version string, commands []string, err error) {
	c := globalCommand{action: addAction, pkg: name, args: []string{"require", name, "--with-dependencies"}, quiet: []string{noProgress}}
	if err := c.checkName(name); err != nil {
		return "", nil, err
	}

	added, err := s.change(ctx, c, say)
	if err != nil {
		return "", nil, err
	}

	return added.Version, added.Commands, nil
}

// checkName returns a *GlobalError when name is no name of a package, so that
// Composer never reads one as an option.
func (c globalCommand) checkName(name string) error {
	if packageName.MatchString(name) {
		return nil
	}

	return c.refused(ownReason(fmt.Sprintf("%q is no name of a package", c.pkg), "composer.global_bad_name", c.pkg))
}

// change runs c and returns what installed.json then holds of its package.
func (s *Service) change(ctx context.Context, c globalCommand, say func(string)) (GlobalPackage, error) {
	if _, err := s.runGlobal(ctx, c, say); err != nil {
		return GlobalPackage{}, err
	}

	return s.installedGlobal(c.pkg)
}
