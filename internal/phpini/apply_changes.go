package phpini

import (
	"bytes"
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/home"
)

// apply runs the steps of Writing safely that follow the lock.
func (s *Service) apply(ctx context.Context, changes []Change, opts ApplyOptions) (ApplyResult, error) {
	return s.applyThen(ctx, changes, opts, nil)
}

// applyThen is apply with a step, before, that runs once PHP started cleanly
// with every new php.ini and before anything is written: an import checks
// there that each php.ini is still the one it read. An error of before stops
// the call, and nothing is written. Without a step, before is nil.
//
// It stages the php.ini of each version from the layers as edited, checks
// them, and only then keeps the php.ini files that opts.Force lets it
// replace, writes the layers and renames the new php.ini files in place
// (Writing safely, steps 3 to 7). So a check that fails leaves no backup.
func (s *Service) applyThen(ctx context.Context, changes []Change, opts ApplyOptions, before func() error) (ApplyResult, error) {
	edited, versions, err := s.planChanges(changes, opts)
	if err != nil || (len(versions) == 0 && !edited.changed()) {
		return ApplyResult{}, err
	}

	staged, err := s.stage(ctx, versions, edited)
	if err != nil {
		return ApplyResult{}, err
	}

	if err := lastStep(versions, opts, before); err != nil {
		return ApplyResult{}, errors.Join(err, removeStaged(staged))
	}

	var kept editedCopies
	if opts.Force {
		if kept, err = s.keepEdited(versions); err != nil {
			return ApplyResult{}, errors.Join(err, removeStaged(staged))
		}
	}

	if err := edited.write(s.home); err != nil {
		return ApplyResult{}, errors.Join(err, removeStaged(staged))
	}

	result, err := s.commit(staged)

	return kept.noted(result), err
}

// planChanges makes changes in memory, and returns the layers as edited and
// the versions that a call regenerates. It makes the checks that come before
// anything is written and that read no php.ini but the one of now (Writing
// safely, steps 2 and 3).
func (s *Service) planChanges(changes []Change, opts ApplyOptions) (editedLayers, []build, error) {
	edited, err := s.editLayers(changes)
	if err != nil {
		return nil, nil, err
	}

	versions, err := s.toRegenerate(edited, opts.Force)
	if err != nil {
		return nil, nil, err
	}

	if !opts.Force {
		if err := checkHandEdits(versions); err != nil {
			return nil, nil, err
		}
	}

	return edited, versions, checkReadOnly(edited.changedPaths(), versions)
}

// lastStep runs what comes between the last PHP and the first write (Writing
// safely, step 6): PHP takes its time to start in every version, so the
// php.ini files are looked at again for an edit that someone made in the
// meantime, unless opts.Force, and then before runs.
func lastStep(versions []build, opts ApplyOptions, before func() error) error {
	if !opts.Force {
		if err := checkHandEdits(versions); err != nil {
			return err
		}
	}

	if before != nil {
		return before()
	}

	return nil
}

// checkChanges returns the error that stops ApplyChanges before it starts a
// PHP, for a command that only says what it would do. It writes nothing.
func (s *Service) checkChanges(changes []Change, opts ApplyOptions) error {
	edited, versions, err := s.planChanges(changes, opts)
	if err != nil {
		return err
	}

	global, err := edited.read(s.home.GlobalLayerPath())
	if err != nil {
		return err
	}

	for _, v := range versions {
		if _, _, err := s.renderVersion(v, global, edited); err != nil {
			return err
		}
	}

	return nil
}

// toRegenerate returns the versions that a call regenerates, sorted as
// numbers: every version that a layer with edits reaches, and, of the
// versions that only layers left as they are reach, those whose php.ini
// refresh regenerates.
func (s *Service) toRegenerate(edited editedLayers, force bool) ([]build, error) {
	var written, left []build

	for _, layer := range edited {
		if layer.changed() {
			written = append(written, layer.reach...)
		} else {
			left = append(left, layer.reach...)
		}
	}

	written = uniqueBuilds(written)
	left = slices.DeleteFunc(uniqueBuilds(left), func(b build) bool { return slices.Contains(written, b) })

	stale, err := s.staleVersions(left, force)
	if err != nil {
		return nil, err
	}

	return uniqueBuilds(append(written, stale...)), nil
}

// uniqueBuilds returns builds sorted as numbers, each version once.
func uniqueBuilds(builds []build) []build {
	slices.SortFunc(builds, func(a, b build) int { return home.CompareMinor(a.minor, b.minor) })

	return slices.Compact(builds)
}

// editedLayer is the layer file that changes edit, with the changes made in
// memory (Writing safely, step 2).
type editedLayer struct {
	// path is the layer file.
	path string
	// old is its text before the changes, and text its text after them.
	old, text []byte
	// layer is what text says.
	layer Layer
	// reach is the versions that the layer affects.
	reach []build
}

// editedLayers are the layer files that the changes of a call edit, one
// each: the global layer first, and then the others in the order of their
// first change.
type editedLayers []editedLayer

// editLayers makes the changes in memory: those of one layer join into one
// change, and each layer is read, edited and read again as a layer. The global
// layer is edited before the others, which may compare with it (see
// TurnExtension). A call with no change edits the global layer with no edit,
// which reaches every installed version.
func (s *Service) editLayers(changes []Change) (editedLayers, error) {
	var edited editedLayers

	joined := joinChanges(changes)
	slices.SortStableFunc(joined, globalFirst)

	for _, change := range joined {
		path, reach, err := s.target(change.Version)
		if err != nil {
			return nil, err
		}

		global, err := s.givenBy(edited, change.Version)
		if err != nil {
			return nil, err
		}

		layer, err := editLayer(path, change, global)
		if err != nil {
			return nil, err
		}

		layer.reach = reach
		edited = append(edited, layer)
	}

	return edited, nil
}

// globalFirst sorts the change of the global layer before every other one.
func globalFirst(a, b Change) int {
	switch {
	case a.Version == b.Version:
		return 0
	case a.Version == "":
		return -1
	case b.Version == "":
		return 1
	default:
		return 0
	}
}

// givenBy returns the layer that gives version what its own layer leaves
// unsaid: the global layer, as edited leaves it. The global layer itself,
// with version "", compares with none.
func (s *Service) givenBy(edited editedLayers, version string) (Layer, error) {
	if version == "" {
		return Layer{}, nil
	}

	return edited.read(s.home.GlobalLayerPath())
}

// joinChanges returns one change for each layer that changes edit, in the
// order of their first change, with the edits of the layer in the order
// given. No change gives a change to the global layer with no edit.
func joinChanges(changes []Change) []Change {
	if len(changes) == 0 {
		return []Change{{}}
	}

	var joined []Change

	for _, change := range changes {
		i := slices.IndexFunc(joined, func(j Change) bool { return j.Version == change.Version })
		if i < 0 {
			joined = append(joined, Change{Version: change.Version, Edits: slices.Clone(change.Edits)})

			continue
		}

		joined[i].Edits = append(joined[i].Edits, change.Edits...)
	}

	return joined
}

// editLayer reads the layer file at path, makes each edit of change to its
// text, and reads the result as a layer, all in memory.
func editLayer(path string, change Change, global Layer) (editedLayer, error) {
	old, err := readLayerText(path)
	if err != nil {
		return editedLayer{}, err
	}

	text, err := change.edit(path, old, global)
	if err != nil {
		return editedLayer{}, err
	}

	layer, err := parseLayer(path, text)
	if err != nil {
		return editedLayer{}, err
	}

	return editedLayer{path: path, old: old, text: text, layer: layer}, nil
}

// changed reports whether the edits left the text of l other than it was.
func (l editedLayer) changed() bool {
	return !bytes.Equal(l.text, l.old)
}

// changed reports whether the edits changed any layer.
func (e editedLayers) changed() bool {
	return slices.ContainsFunc(e, editedLayer.changed)
}

// read returns the layer of the file at path: for a file that the changes
// edit, the layer as the edits leave it, and for every other file, the
// layer as the file holds it.
func (e editedLayers) read(path string) (Layer, error) {
	for _, layer := range e {
		if layer.path == path {
			return layer.layer, nil
		}
	}

	return ReadLayer(path)
}

// write writes the text of l as its layer file in one step, unless the
// edits left the text as it was.
func (l editedLayer) write(h home.Home) error {
	if !l.changed() {
		return nil
	}

	return writeLayerText(h, l.path, l.text)
}

// write writes each layer that the edits changed, one after the other. It
// stops at the first that fails.
func (e editedLayers) write(h home.Home) error {
	for _, layer := range e {
		if err := layer.write(h); err != nil {
			return err
		}
	}

	return nil
}
