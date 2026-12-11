package phpini

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// refreshed returns writing with the versions that refresh regenerated,
// for a command whose names the layer already says as asked.
func (s *Service) refreshed(ctx context.Context, writing Writing, version string, force bool) (Writing, error) {
	result, err := s.refresh(ctx, version, force)
	writing.addVersions(result)

	return writing, err
}

// leftAsItWas ends an edit whose copy did not change: the layer is not
// written, and each version that its layer reaches is refreshed, as for a
// command whose names the layer already says. An error that wrote nothing
// returns no result.
func (s *Service) leftAsItWas(ctx context.Context, req EditRequest) (roundOutcome, error) {
	writing, err := s.refreshed(ctx, newWriting(req.Version), req.Version, req.Force)
	if failedWithoutWriting(err) {
		return roundOutcome{}, err
	}

	return roundOutcome{result: EditResult{Outcome: EditUnchanged, Writing: writing}}, err
}

// refresh finishes the job of an earlier run that stopped at a rename
// (Writing safely, step 7): every command regenerates from the layers, so
// running the same command again must leave each php.ini as the layers
// say, even when the command has no name left to change. It regenerates,
// with every step of Writing safely, each version that the layer of
// version reaches whose php.ini differs from what the layers render now,
// and each one that has no php.ini, which has no edit to lose. A php.ini
// that matches is not checked with PHP and not written, so a run that
// changes nothing starts no PHP. A php.ini that someone edited by hand, or
// that has no phpv-hash line, is regenerated only when force asks to
// overwrite it, as a run that changes a name does; otherwise it stays as
// it is, with no error.
func (s *Service) refresh(ctx context.Context, version string, force bool) (ApplyResult, error) {
	_, versions, err := s.target(version)
	if err != nil {
		return ApplyResult{}, err
	}

	stale, err := s.staleVersions(versions, force)
	if err != nil || len(stale) == 0 {
		return ApplyResult{}, err
	}

	return s.apply(ctx, Change{Version: version}, ApplyOptions{Force: force, only: stale})
}

// staleVersions returns the versions among versions that refresh
// regenerates.
func (s *Service) staleVersions(versions []build, force bool) ([]build, error) {
	var stale []build

	for _, b := range versions {
		differs, err := s.differsFromLayers(b, force)
		if err != nil {
			return nil, err
		}

		if differs {
			stale = append(stale, b)
		}
	}

	return stale, nil
}

// differsFromLayers reports whether refresh regenerates the php.ini of b:
// it has none, or it is a file that phpv generated and that is not what the
// layers render now, or it is one that phpv did not generate and force
// overwrites it. It runs no PHP.
func (s *Service) differsFromLayers(b build, force bool) (bool, error) {
	text, err := os.ReadFile(b.iniPath())
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}

	if err != nil {
		return false, fmt.Errorf("read the php.ini of %s: %w", b.minor, err)
	}

	if Edited(text) {
		return force, nil
	}

	global, version, err := s.readLayers(b.minor)
	if err != nil {
		return false, err
	}

	base, merged, err := b.mergeLayers(global, version)
	if err != nil {
		return false, err
	}

	return !bytes.Equal(text, render(base, merged)), nil
}
