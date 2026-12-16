package phpini

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
)

// enableWhatLoads turns on the extensions names as setExtensions does, and
// when the PHP of a version prints that it could not load some of the names
// that this run turns on, it leaves those out and turns on the rest, until
// no name is left to leave out. Each round starts every PHP once, so the
// rounds are at most one more than the names that fail. It returns the
// Writing of the last round, and what the rounds left out, with the line of
// PHP for each version. When every name is left out, nothing is written.
// Any other failure, like a warning that names no library or an extension
// that was on before this run, is the error of setExtensions.
func (s *Service) enableWhatLoads(ctx context.Context, req ExtensionRequest, names []string) (Writing, []NotLoadedExtension, error) {
	left := []NotLoadedExtension{}

	for len(names) > 0 {
		writing, err := s.setExtensions(ctx, req, names)

		out := notLoaded(err, writing.Changed)
		if len(out) == 0 {
			return writing, sortNotLoaded(left), err
		}

		left = append(left, out...)
		names = withoutNotLoaded(names, out)
	}

	return newWriting(req.Version), sortNotLoaded(left), nil
}

// notLoaded returns what the failed checks of err say that PHP could not
// load, among the names that the run turns on: one entry for each version
// and each name whose line names it. A line that names a library that the
// run does not turn on is not one of them, so the error stays.
func notLoaded(err error, changed []ChangedName) []NotLoadedExtension {
	failures, ok := errors.AsType[checkFailures](err)
	if !ok {
		return nil
	}

	var out []NotLoadedExtension

	for _, check := range failures.checks() {
		for _, line := range check.Err.Lines {
			if left, found := leftOut(check.Version, line, changed); found && !slices.Contains(out, left) {
				out = append(out, left)
			}
		}
	}

	return out
}

// leftOut returns the extension that line, a startup line of the PHP of
// version, says could not load, when the run turns it on.
func leftOut(version, line string, changed []ChangedName) (NotLoadedExtension, bool) {
	library, ok := phpexec.NotLoaded(line)
	if !ok {
		return NotLoadedExtension{}, false
	}

	name := ExtensionOf(library)

	turnsOn := slices.ContainsFunc(changed, func(c ChangedName) bool { return c.Kind == KindExtension && c.Name == name })

	return NotLoadedExtension{Name: name, Version: version, Reason: line}, turnsOn
}

// withoutNotLoaded returns names without the extensions of out.
func withoutNotLoaded(names []string, out []NotLoadedExtension) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return slices.ContainsFunc(out, func(left NotLoadedExtension) bool { return left.Name == name })
	})
}

// sortNotLoaded sorts left by name, then by version as numbers.
func sortNotLoaded(left []NotLoadedExtension) []NotLoadedExtension {
	slices.SortFunc(left, func(a, b NotLoadedExtension) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), home.CompareMinor(a.Version, b.Version))
	})

	return left
}
