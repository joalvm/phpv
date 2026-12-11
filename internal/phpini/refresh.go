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
func (s *Service) refreshed(ctx context.Context, writing Writing, version string) (Writing, error) {
	result, err := s.refresh(ctx, version)
	writing.addVersions(result)

	return writing, err
}

// refresh finishes the job of an earlier run that stopped at a rename
// (Writing safely, step 7): every command regenerates from the layers, so
// running the same command again must leave each php.ini as the layers
// say, even when the command has no name left to change. It regenerates,
// with every step of Writing safely, each version that the layer of
// version reaches whose php.ini phpv generated and whose text differs
// from what the layers render now. A php.ini that matches is not checked
// with PHP and not written, so a run that changes nothing starts no PHP.
// A php.ini that someone edited by hand, or that has no phpv-hash line,
// and a version without a php.ini stay as they are, as they do when
// nothing changes.
func (s *Service) refresh(ctx context.Context, version string) (ApplyResult, error) {
	_, versions, err := s.target(version)
	if err != nil {
		return ApplyResult{}, err
	}

	stale, err := s.staleVersions(versions)
	if err != nil || len(stale) == 0 {
		return ApplyResult{}, err
	}

	return s.apply(ctx, Change{Version: version}, ApplyOptions{only: stale})
}

// staleVersions returns the versions among versions whose php.ini phpv
// generated and the layers now render differently.
func (s *Service) staleVersions(versions []build) ([]build, error) {
	var stale []build

	for _, b := range versions {
		differs, err := s.differsFromLayers(b)
		if err != nil {
			return nil, err
		}

		if differs {
			stale = append(stale, b)
		}
	}

	return stale, nil
}

// differsFromLayers reports whether the php.ini of b is a file that phpv
// generated and that is not what the layers render now. It runs no PHP.
func (s *Service) differsFromLayers(b build) (bool, error) {
	text, err := os.ReadFile(b.iniPath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("read the php.ini of %s: %w", b.minor, err)
	}

	if Edited(text) {
		return false, nil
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
