package composer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joalvm/phpv/internal/phpexec"
)

// defaultStatesWait is how long GlobalStates lets Composer read the new
// versions of the global packages.
const defaultStatesWait = 30 * time.Second

// GlobalState is what Composer says of a new version of a global package.
type GlobalState struct {
	// Name is the name of the package, as GlobalPackages gives it.
	Name string

	// Latest is the highest version that Composer knows of, without the v
	// that goes before a digit.
	Latest string

	// Behind reports that Latest is newer than the installed version, and can
	// be installed.
	Behind bool

	// Asked is what composer.json asks of the package, like ^1.0, without
	// what cannot be printed.
	Asked string

	// Allowed reports that Latest meets what composer.json asks of the
	// package, so composer global update reaches it. It is false for what
	// phpv cannot compare.
	Allowed bool
}

// outdatedCommand is what Composer is asked to tell what is outdated.
func outdatedCommand() globalCommand {
	return globalCommand{action: outdatedAction, args: []string{"outdated", "--direct", "--all"}, quiet: []string{"--format=json"}}
}

// GlobalStates returns the state of each global package that Composer names,
// in the order of GlobalPackages, and none without packages, which runs
// nothing. It changes nothing and takes no lock.
//
// A Composer that does not answer in 30 seconds, or in the wait of
// WithPHPWait, is a *phpexec.TimeoutError, and one that prints no list of
// packages is a *GlobalError. Its other errors are those of Launch.
func (s *Service) GlobalStates(ctx context.Context) ([]GlobalState, error) {
	names, err := s.GlobalPackages()
	if err != nil || len(names) == 0 {
		return nil, err
	}

	wait := s.statesWait()

	runCtx, cancel := context.WithTimeoutCause(ctx, wait, &phpexec.TimeoutError{Exe: s.activePHP(), Wait: wait})
	defer cancel()

	out, err := s.runGlobal(runCtx, outdatedCommand(), nil)
	if err != nil {
		if timeout, ok := errors.AsType[*phpexec.TimeoutError](context.Cause(runCtx)); ok {
			return nil, timeout
		}

		return nil, err
	}

	found, ok := readOutdated(out)
	if !ok {
		return nil, outdatedCommand().refused(ownReason("it printed no list of packages", "composer.global_no_list"))
	}

	return s.compared(names, found)
}

// statesWait returns how long GlobalStates lets Composer run.
func (s *Service) statesWait() time.Duration {
	return cmp.Or(s.phpWait, defaultStatesWait)
}

// compared returns the state of each of names that found holds, with what
// composer.json asks of it.
func (s *Service) compared(names []string, found map[string]GlobalState) ([]GlobalState, error) {
	asked, err := s.globalConstraints()
	if err != nil {
		return nil, err
	}

	states := make([]GlobalState, 0, len(names))

	for _, name := range names {
		state, ok := found[strings.ToLower(name)]
		if !ok {
			continue
		}

		state.Name, state.Asked = name, printable(asked[name])
		state.Allowed = allowsLatest(asked[name], state.Latest)
		states = append(states, state)
	}

	return states, nil
}

// globalConstraints returns what the composer.json of the folder of Composer
// requires, by the name of the package. A constraint that is no text is "".
func (s *Service) globalConstraints() (map[string]string, error) {
	path := filepath.Join(s.home.ComposerDir(), manifestFile)

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read the constraints of the global packages in %s: %w", path, err)
	}

	var manifest struct {
		Require map[string]any `json:"require"`
	}

	// A file that is no composer.json requires nothing.
	if err := json.Unmarshal(data, &manifest); err != nil {
		return map[string]string{}, nil //nolint:nilerr // GlobalPackages reads the same file and names no package in it.
	}

	asked := map[string]string{}

	for name, value := range manifest.Require {
		asked[name], _ = value.(string)
	}

	return asked, nil
}

// allowsLatest reports whether the version latest meets the constraint asked.
// What phpv cannot read, like a branch or a stability flag, does not allow it.
func allowsLatest(asked, latest string) bool {
	constraint, err := ParseConstraint(asked)
	if err != nil {
		return false
	}

	version, err := ParsePackageVersion(latest)
	if err != nil {
		return false
	}

	allowed, known := constraint.AllowsPackage(version)

	return allowed && known
}

// outdatedPackage is a package as composer global outdated lists it.
type outdatedPackage struct {
	Name   string `json:"name"`
	Latest string `json:"latest"`
	Status string `json:"latest-status"`
}

// state returns what p says of its package, and false for a status that
// Composer does not give or a version that is not printable ASCII.
func (p outdatedPackage) state() (GlobalState, bool) {
	latest := withoutV(p.Latest)
	if latest == "" || !isPrintable(latest) {
		return GlobalState{}, false
	}

	switch p.Status {
	case "semver-safe-update", "update-possible":
		return GlobalState{Latest: latest, Behind: true}, true
	case "up-to-date", "cooldown":
		return GlobalState{Latest: latest}, true
	default:
		return GlobalState{}, false
	}
}

// withoutV returns version without the v that goes before a digit.
func withoutV(version string) string {
	if len(version) > 1 && version[0] == 'v' && version[1] >= '0' && version[1] <= '9' {
		return version[1:]
	}

	return version
}

// readOutdated returns the state of each package that the document in out
// lists, by its name in lowercase, and false when out has no list. Composer
// prints an empty list, [], when nothing is installed.
func readOutdated(out string) (map[string]GlobalState, bool) {
	document := fromDocument(out)
	if document == "" {
		return nil, hasEmptyList(out)
	}

	var listed struct {
		Installed []json.RawMessage `json:"installed"`
	}

	// What follows the document, like a notice of PHP at its end, is not read.
	if err := json.NewDecoder(strings.NewReader(document)).Decode(&listed); err != nil || listed.Installed == nil {
		return nil, false
	}

	found := map[string]GlobalState{}

	for _, raw := range listed.Installed {
		var entry outdatedPackage
		if err := json.Unmarshal(raw, &entry); err != nil {
			continue
		}

		name := strings.ToLower(entry.Name)
		if _, repeated := found[name]; repeated {
			continue
		}

		if state, ok := entry.state(); ok {
			found[name] = state
		}
	}

	return found, true
}

// hasEmptyList reports whether a line of out is the empty list.
func hasEmptyList(out string) bool {
	for line := range strings.Lines(out) {
		if strings.TrimSpace(line) == "[]" {
			return true
		}
	}

	return false
}
