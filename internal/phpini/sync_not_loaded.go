package phpini

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/phpexec"
)

// turnedOnIn is an extension that changes turn on in the version minor.
type turnedOnIn struct {
	version, name string
}

// applyLoading is apply that, with opts.LeaveNotLoaded, leaves out of changes
// each extension that they turn on and PHP prints that it could not load, and
// applies the rest, until no name is left to leave out. Each round starts PHP
// once, so the rounds are at most one more than the names that fail. When every
// edit is left out, nothing is written. Any other failure, like a warning that
// names no library or an extension that was on before the changes, is the error
// of apply: that of the round that finds it when no name is left to turn on,
// since a round that turns on nothing starts no PHP, and would hide it.
func (s *Service) applyLoading(ctx context.Context, changes []Change, opts ApplyOptions) (ApplyResult, error) {
	if !opts.LeaveNotLoaded {
		return s.apply(ctx, changes, opts)
	}

	turned, err := s.turnedOnBy(changes)
	if err != nil {
		return ApplyResult{}, err
	}

	left := []NotLoadedExtension{}

	for {
		result, err := s.apply(ctx, changes, opts)

		out, others := notLoaded(err, turned)
		if len(out) == 0 || others && !turnsOnMore(turned, out) {
			result.NotLoaded = sortNotLoaded(left)

			return result, err
		}

		left = append(left, out...)
		changes = withoutNotLoaded(changes, out)
		turned = slices.DeleteFunc(turned, func(t turnedOnIn) bool { return isLeft(out, t.name) })

		if len(changes) == 0 {
			return ApplyResult{NotLoaded: sortNotLoaded(left)}, nil
		}
	}
}

// turnedOnBy returns the extensions that changes turn on in each installed
// version: the ones that its layers do not turn on now, and do once the changes
// are made.
func (s *Service) turnedOnBy(changes []Change) ([]turnedOnIn, error) {
	edited, err := s.editLayers(changes)
	if err != nil {
		return nil, err
	}

	var turned []turnedOnIn

	for _, change := range changes {
		_, targets, err := s.target(change.Version)
		if err != nil {
			return nil, err
		}

		for _, v := range targets {
			now, then, err := s.extensionsBeforeAndAfter(v.minor, edited)
			if err != nil {
				return nil, err
			}

			turned = append(turned, newlyOn(v.minor, now, then, turned)...)
		}
	}

	return turned, nil
}

// newlyOn returns the extensions of minor that then turns on and now does
// not, but those that turned has.
func newlyOn(minor string, now, then map[string]bool, turned []turnedOnIn) []turnedOnIn {
	var on []turnedOnIn

	for _, name := range slices.Sorted(maps.Keys(then)) {
		one := turnedOnIn{version: minor, name: name}
		if then[name] && !now[name] && !slices.Contains(turned, one) {
			on = append(on, one)
		}
	}

	return on
}

// extensionsBeforeAndAfter returns what the layers of the version minor say of
// the extensions now, and what they say once edited is written.
func (s *Service) extensionsBeforeAndAfter(minor string, edited editedLayers) (now, then map[string]bool, err error) {
	path, err := s.home.LayerPath(minor)
	if err != nil {
		return nil, nil, err
	}

	if now, err = extensionsOf(ReadLayer, s.home.GlobalLayerPath(), path); err != nil {
		return nil, nil, err
	}

	then, err = extensionsOf(edited.read, s.home.GlobalLayerPath(), path)

	return now, then, err
}

// extensionsOf returns what the layers at paths, as read gives them, say of
// the extensions, each one over the ones before it.
func extensionsOf(read func(string) (Layer, error), paths ...string) (map[string]bool, error) {
	states := map[string]bool{}

	for _, path := range paths {
		layer, err := read(path)
		if err != nil {
			return nil, err
		}

		maps.Copy(states, layer.Extensions)
	}

	return states, nil
}

// notLoaded returns what the failed checks of err say that PHP could not load,
// among the extensions turned on: one entry for each version and each name
// whose line names it. A line that names a library that is not turned on is not
// one of them, nor is any other line: others reports whether the checks have
// one.
func notLoaded(err error, turned []turnedOnIn) (out []NotLoadedExtension, others bool) {
	failures, ok := errors.AsType[checkFailures](err)
	if !ok {
		return nil, false
	}

	for _, check := range failures.checks() {
		for _, line := range check.Err.Lines {
			left, found := leftOut(check.Version, line, turned)
			others = others || !found

			if found && !slices.Contains(out, left) {
				out = append(out, left)
			}
		}
	}

	return out, others
}

// turnsOnMore reports whether turned has an extension that is not in out, so
// the changes still turn on something without those of out.
func turnsOnMore(turned []turnedOnIn, out []NotLoadedExtension) bool {
	return slices.ContainsFunc(turned, func(t turnedOnIn) bool { return !isLeft(out, t.name) })
}

// isLeft reports whether out has the extension name.
func isLeft(out []NotLoadedExtension, name string) bool {
	return slices.ContainsFunc(out, func(left NotLoadedExtension) bool { return left.Name == name })
}

// leftOut returns the extension that line, a startup line of the PHP of
// version, says could not load, when it is turned on there.
func leftOut(version, line string, turned []turnedOnIn) (NotLoadedExtension, bool) {
	library, ok := phpexec.NotLoaded(line)
	if !ok {
		return NotLoadedExtension{}, false
	}

	name := ExtensionOf(library)

	return NotLoadedExtension{Name: name, Version: version, Reason: line}, slices.Contains(turned, turnedOnIn{version: version, name: name})
}

// withoutNotLoaded returns changes without the edits of the extensions of out,
// and without the changes that are left with no edit.
func withoutNotLoaded(changes []Change, out []NotLoadedExtension) []Change {
	kept := slices.Clone(changes)
	for i := range kept {
		kept[i].Edits = slices.DeleteFunc(slices.Clone(kept[i].Edits), func(e Edit) bool { return isLeft(out, extensionEdited(e)) })
	}

	return slices.DeleteFunc(kept, func(c Change) bool { return len(c.Edits) == 0 })
}

// extensionEdited returns the extension that e edits, or "" for a setting.
func extensionEdited(e Edit) string {
	switch e := e.(type) {
	case SetExtension:
		return e.Name
	case RemoveExtension:
		return e.Name
	case TurnExtension:
		return e.Name
	}

	return ""
}

// sortNotLoaded sorts left by name.
func sortNotLoaded(left []NotLoadedExtension) []NotLoadedExtension {
	slices.SortStableFunc(left, func(a, b NotLoadedExtension) int { return strings.Compare(a.Name, b.Name) })

	return left
}
